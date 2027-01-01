package custom

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"warden/services/alerts/internal/chartimg"
	"warden/services/alerts/internal/chartsend"
	"warden/services/alerts/internal/database"
	"warden/services/alerts/internal/prefs"
	"warden/services/alerts/internal/telegram"
)

const sendTimeout = 30 * time.Second

type Notifier struct {
	bot       *telegram.Bot
	recipient *telegram.Recipient
	charts    *chartsend.Sender
}

func NewNotifier(bot *telegram.Bot, recipient *telegram.Recipient, charts *chartsend.Sender) *Notifier {
	return &Notifier{bot: bot, recipient: recipient, charts: charts}
}

func (n *Notifier) SendMuted(alert database.CustomAlert, maxPerHour int) {
	if n.bot == nil || n.recipient == nil {
		return
	}
	html := fmt.Sprintf(
		"🔕 <b>%s</b>\nПравило сработало больше %d раз за час и приостановлено до конца часа. Стоит сузить условия.",
		alert.Name, maxPerHour,
	)
	go n.sendOne(alert.UserID, nil, prefs.ChartPref{}, html, "")
}

func (n *Notifier) Send(alert database.CustomAlert, event TriggeredEvent) {
	if n.bot == nil || n.recipient == nil {
		return
	}
	photo := n.charts.Prepare(chartsend.Request{
		Exchange: event.Exchange,
		Market:   event.Market,
		Symbol:   event.Symbol,
		Price:    event.Price,
		Markers:  []chartimg.Marker{{Color: chartimg.ColorAlert, Above: true}},
	})
	pref := prefs.ChartPref{Enabled: alert.TgChartEnabled, Interval: alert.TgChartInterval}
	go n.sendOne(alert.UserID, photo, pref, formatHTML(alert, event), event.Symbol)
}

func (n *Notifier) sendOne(userID uuid.UUID, photo *chartsend.Photo, pref prefs.ChartPref, html, symbol string) {
	ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
	defer cancel()

	chatID, err := n.recipient.ChatID()
	if err != nil {
		if errors.Is(err, telegram.ErrNotConfigured) {
			return
		}
		slog.Error("custom alerts tg: get chat id failed", "user_id", userID, "error", err)
		return
	}
	if photo != nil {
		err = photo.Send(ctx, chatID, pref, html)
	} else {
		err = n.bot.SendHTML(ctx, chatID, html)
	}
	if err != nil {
		slog.Error("custom alerts tg: send failed", "user_id", userID, "symbol", symbol, "error", err)
	}
}

func formatHTML(alert database.CustomAlert, event TriggeredEvent) string {
	lines := make([]string, 0, len(event.Values))
	keys := make([]string, 0, len(event.Values))
	for key := range event.Values {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	for _, key := range keys {
		lines = append(lines, formatValueLine(key, event.Values[key], event.Ratios[key], event.Sides[key]))
	}

	return fmt.Sprintf(
		"🔔 <b>%s</b> · <b><code>%s</code></b>\n%s\nЦена: %s · %s",
		alert.Name,
		event.Symbol,
		strings.Join(lines, "\n"),
		formatPrice(event.Price),
		humanMarket(event.Exchange, event.Market),
	)
}

func formatValueLine(key string, value, ratio float64, side string) string {
	metric, window := splitValueKey(key)
	label := metricLabel(metric)
	unit := metricUnit(metric)

	var formatted string
	switch unit {
	case "usd":
		formatted = "$" + formatCompactUSD(value)
	case "percent":
		formatted = strconv.FormatFloat(value, 'f', 2, 64) + "%"
	default:
		formatted = strconv.FormatFloat(value, 'f', 0, 64)
	}

	line := fmt.Sprintf("%s за %s: %s", label, window, formatted)
	if side == "buy" {
		line += " · 🟢 покупка"
	} else if side == "sell" {
		line += " · 🔴 продажа"
	}
	if ratio > 0 {
		line += fmt.Sprintf(" — в %s раз выше обычного", strconv.FormatFloat(ratio, 'f', 1, 64))
	}
	return line
}

func splitValueKey(key string) (string, string) {
	idx := strings.LastIndex(key, "_")
	if idx <= 0 {
		return key, ""
	}
	return key[:idx], key[idx+1:]
}

func metricLabel(metric string) string {
	for _, spec := range Metrics {
		if spec.Metric == metric {
			return spec.Label
		}
	}
	return metric
}

func metricUnit(metric string) string {
	for _, spec := range Metrics {
		if spec.Metric == metric {
			return spec.Unit
		}
	}
	return ""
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
	case exchange == "okx" && market == "swap":
		return "OKX Swap"
	}
	return exchange + " " + market
}

func formatPrice(v float64) string {
	return "$" + strconv.FormatFloat(v, 'f', -1, 64)
}

func formatCompactUSD(v float64) string {
	abs := v
	if abs < 0 {
		abs = -abs
	}
	switch {
	case abs >= 1_000_000_000:
		return strconv.FormatFloat(v/1_000_000_000, 'f', 2, 64) + "B"
	case abs >= 1_000_000:
		return strconv.FormatFloat(v/1_000_000, 'f', 2, 64) + "M"
	case abs >= 1_000:
		return strconv.FormatFloat(v/1_000, 'f', 0, 64) + "K"
	default:
		return strconv.FormatFloat(v, 'f', 0, 64)
	}
}
