package notifier

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"

	"warden/services/alerts/internal/chartimg"
	"warden/services/alerts/internal/chartsend"
	"warden/services/alerts/internal/database"
	"warden/services/alerts/internal/prefs"
	"warden/services/alerts/internal/telegram"
)

type Dispatcher struct {
	repo      *database.AlertsRepo
	trendRepo *database.TrendAlertsRepo
	prefs     *prefs.Cache
	nc        *nats.Conn
	bot       *telegram.Bot
	recipient *telegram.Recipient
	charts    *chartsend.Sender
}

func NewDispatcher(repo *database.AlertsRepo, trendRepo *database.TrendAlertsRepo, prefs *prefs.Cache, nc *nats.Conn, bot *telegram.Bot, recipient *telegram.Recipient, charts *chartsend.Sender) *Dispatcher {
	return &Dispatcher{repo: repo, trendRepo: trendRepo, prefs: prefs, nc: nc, bot: bot, recipient: recipient, charts: charts}
}

type TriggeredEvent struct {
	AlertID     uuid.UUID `json:"alert_id"`
	UserID      uuid.UUID `json:"user_id"`
	Exchange    string    `json:"exchange"`
	Market      string    `json:"market"`
	Symbol      string    `json:"symbol"`
	Level       float64   `json:"level"`
	Price       float64   `json:"price"`
	TriggeredAt time.Time `json:"triggered_at"`
}

type TrendTriggeredEvent struct {
	AlertID     uuid.UUID `json:"alert_id"`
	UserID      uuid.UUID `json:"user_id"`
	Exchange    string    `json:"exchange"`
	Market      string    `json:"market"`
	Symbol      string    `json:"symbol"`
	T1          int64     `json:"t1"`
	P1          float64   `json:"p1"`
	T2          int64     `json:"t2"`
	P2          float64   `json:"p2"`
	Direction   string    `json:"direction"`
	LineValue   float64   `json:"line_value"`
	Price       float64   `json:"price"`
	TriggeredAt time.Time `json:"triggered_at"`
}

func (d *Dispatcher) Fire(ctx context.Context, alert database.Alert, price float64) error {
	if err := d.repo.MarkTriggered(ctx, alert.ID, price); err != nil {
		return fmt.Errorf("mark triggered: %w", err)
	}

	evt := TriggeredEvent{
		AlertID:     alert.ID,
		UserID:      alert.UserID,
		Exchange:    alert.Exchange,
		Market:      alert.Market,
		Symbol:      alert.Symbol,
		Level:       alert.Price,
		Price:       price,
		TriggeredAt: time.Now().UTC(),
	}

	data, err := json.Marshal(evt)
	if err != nil {
		return fmt.Errorf("marshal event: %w", err)
	}

	subject := fmt.Sprintf("alert.triggered.%s.%s", alert.Exchange, alert.Market)
	if err := d.nc.Publish(subject, data); err != nil {
		slog.Error("publish alert.triggered failed", "subject", subject, "alert_id", alert.ID, "error", err)
	}

	if d.bot != nil && d.recipient != nil {
		go d.sendTelegram(alert, price)
	}
	return nil
}

func (d *Dispatcher) FireTrend(ctx context.Context, alert database.TrendAlert, price, lineValue float64) error {
	if err := d.trendRepo.MarkTriggered(ctx, alert.ID, price, lineValue); err != nil {
		return fmt.Errorf("mark trend triggered: %w", err)
	}

	evt := TrendTriggeredEvent{
		AlertID:     alert.ID,
		UserID:      alert.UserID,
		Exchange:    alert.Exchange,
		Market:      alert.Market,
		Symbol:      alert.Symbol,
		T1:          alert.T1,
		P1:          alert.P1,
		T2:          alert.T2,
		P2:          alert.P2,
		Direction:   alert.Direction,
		LineValue:   lineValue,
		Price:       price,
		TriggeredAt: time.Now().UTC(),
	}

	data, err := json.Marshal(evt)
	if err != nil {
		return fmt.Errorf("marshal trend event: %w", err)
	}

	subject := fmt.Sprintf("alert.triggered.trend.%s.%s", alert.Exchange, alert.Market)
	if err := d.nc.Publish(subject, data); err != nil {
		slog.Error("publish alert.triggered.trend failed", "subject", subject, "alert_id", alert.ID, "error", err)
	}

	if d.bot != nil && d.recipient != nil {
		go d.sendTelegramTrend(alert, price, lineValue)
	}
	return nil
}

func (d *Dispatcher) sendTelegram(alert database.Alert, price float64) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if d.prefs != nil && !d.prefs.Get(alert.UserID).TgEnabled {
		return
	}

	chatID, err := d.recipient.ChatID()
	if err != nil {
		if errors.Is(err, telegram.ErrNotConfigured) {
			return
		}
		slog.Error("get telegram chat id", "user_id", alert.UserID, "error", err)
		return
	}

	photo := d.charts.Prepare(chartsend.Request{
		Exchange: alert.Exchange,
		Market:   alert.Market,
		Symbol:   alert.Symbol,
		Price:    price,
		Lines:    []chartimg.PriceLine{{Price: alert.Price, Color: chartimg.ColorAlert, Dashed: true}},
		Markers:  []chartimg.Marker{{Color: chartimg.ColorAlert, Above: price < alert.Price}},
	})
	html := formatHTML(alert, price)
	if err := photo.Send(ctx, chatID, d.prefs.Chart(alert.UserID, prefs.ChartPrice), html); err != nil {
		slog.Error("send telegram", "alert_id", alert.ID, "chat_id", chatID, "error", err)
	}
}

func (d *Dispatcher) sendTelegramTrend(alert database.TrendAlert, price, lineValue float64) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if d.prefs != nil && !d.prefs.Get(alert.UserID).TrendTgEnabled {
		return
	}

	chatID, err := d.recipient.ChatID()
	if err != nil {
		if errors.Is(err, telegram.ErrNotConfigured) {
			return
		}
		slog.Error("get telegram chat id", "user_id", alert.UserID, "error", err)
		return
	}

	photo := d.charts.Prepare(chartsend.Request{
		Exchange: alert.Exchange,
		Market:   alert.Market,
		Symbol:   alert.Symbol,
		Price:    price,
		Trends:   []chartimg.TrendLine{{T1Ms: alert.T1 * 1000, P1: alert.P1, T2Ms: alert.T2 * 1000, P2: alert.P2, Color: chartimg.ColorAlert}},
		Markers:  []chartimg.Marker{{Color: chartimg.ColorAlert, Above: alert.Direction == database.TrendDirectionCrossDown}},
	})
	html := formatTrendHTML(alert, price, lineValue)
	if err := photo.Send(ctx, chatID, d.prefs.Chart(alert.UserID, prefs.ChartTrend), html); err != nil {
		slog.Error("send telegram trend", "alert_id", alert.ID, "chat_id", chatID, "error", err)
	}
}

func formatHTML(alert database.Alert, price float64) string {
	icon := "🟢"
	if price < alert.Price {
		icon = "🔴"
	}
	return fmt.Sprintf(
		"%s <b><code>%s</code></b> · уровень %s пересечён\nЦена: %s · %s",
		icon,
		alert.Symbol,
		formatPrice(alert.Price),
		formatPrice(price),
		humanMarket(alert.Exchange, alert.Market),
	)
}

func formatTrendHTML(alert database.TrendAlert, price, lineValue float64) string {
	icon := "🟢"
	arrow := "↗"
	if alert.Direction == database.TrendDirectionCrossDown {
		icon = "🔴"
		arrow = "↘"
	}
	return fmt.Sprintf(
		"%s <b><code>%s</code></b> · трендовая пересечена %s\nЦена: %s · линия: %s · %s",
		icon,
		alert.Symbol,
		arrow,
		formatPrice(price),
		formatPrice(lineValue),
		humanMarket(alert.Exchange, alert.Market),
	)
}

func formatPrice(v float64) string {
	return "$" + strconv.FormatFloat(v, 'f', -1, 64)
}

func humanMarket(exchange, market string) string {
	switch {
	case exchange == "binance" && market == "futures":
		return "Binance Futures"
	case exchange == "bybit" && market == "linear":
		return "Bybit Linear"
	case exchange == "binance" && market == "spot":
		return "Binance Spot"
	case exchange == "bybit" && market == "spot":
		return "Bybit Spot"
	case exchange == "okx" && market == "spot":
		return "OKX Spot"
	case exchange == "gate" && market == "futures":
		return "Gate Futures"
	case exchange == "gate" && market == "spot":
		return "Gate Spot"
	case exchange == "aster" && market == "futures":
		return "Aster Futures"
	case exchange == "aster" && market == "spot":
		return "Aster Spot"
	case exchange == "bitget" && market == "futures":
		return "Bitget Futures"
	case exchange == "bitget" && market == "spot":
		return "Bitget Spot"
	case exchange == "kucoin" && market == "futures":
		return "KuCoin Futures"
	case exchange == "kucoin" && market == "spot":
		return "KuCoin Spot"
	case exchange == "hyperliquid" && market == "futures":
		return "Hyperliquid"
	}
	return exchange + " " + market
}
