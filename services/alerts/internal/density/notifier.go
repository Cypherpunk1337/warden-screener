package density

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"

	"warden/services/alerts/internal/chartimg"
	"warden/services/alerts/internal/chartsend"
	"warden/services/alerts/internal/prefs"
	"warden/services/alerts/internal/telegram"
)

const (
	SubjectNotifyAll = "densitynotify.>"
	sendTimeout      = 30 * time.Second
)

type notification struct {
	UserID          string  `json:"user_id"`
	Mode            string  `json:"mode"`
	Kind            string  `json:"kind"`
	Exchange        string  `json:"exchange"`
	MarketType      string  `json:"market_type"`
	Symbol          string  `json:"symbol"`
	BaseAsset       string  `json:"base_asset"`
	Side            string  `json:"side"`
	Price           float64 `json:"price"`
	VolumeUSDT      float64 `json:"volume_usdt"`
	DistancePercent float64 `json:"distance_percent"`
	Tier            string  `json:"tier"`
	Multiplier      float64 `json:"multiplier"`
	Telegram        bool    `json:"telegram"`
	Cluster         bool    `json:"cluster"`
	PriceFrom       float64 `json:"price_from"`
	PriceTo         float64 `json:"price_to"`
	LevelsCount     int     `json:"levels_count"`
}

type Notifier struct {
	nc        *nats.Conn
	prefs     *prefs.Cache
	bot       *telegram.Bot
	recipient *telegram.Recipient
	charts    *chartsend.Sender
}

func NewNotifier(nc *nats.Conn, prefs *prefs.Cache, bot *telegram.Bot, recipient *telegram.Recipient, charts *chartsend.Sender) *Notifier {
	return &Notifier{nc: nc, prefs: prefs, bot: bot, recipient: recipient, charts: charts}
}

func (n *Notifier) Subscribe() (*nats.Subscription, error) {
	if n.bot == nil || n.recipient == nil {
		return nil, errors.New("telegram bot or auth client not configured")
	}
	sub, err := n.nc.Subscribe(SubjectNotifyAll, n.handleNotify)
	if err != nil {
		return nil, fmt.Errorf("subscribe %s: %w", SubjectNotifyAll, err)
	}
	slog.Info("density tg sink subscribed", "subject", SubjectNotifyAll)
	return sub, nil
}

func (n *Notifier) handleNotify(msg *nats.Msg) {
	var ntf notification
	if err := json.Unmarshal(msg.Data, &ntf); err != nil {
		slog.Warn("density tg: unmarshal failed", "subject", msg.Subject, "error", err)
		return
	}
	if !ntf.Telegram || ntf.UserID == "" {
		return
	}
	userID, err := uuid.Parse(ntf.UserID)
	if err != nil {
		return
	}

	var html string
	if ntf.Kind == "appeared" {
		html = formatAppearedHTML(ntf)
	} else {
		html = formatSignalHTML(ntf)
	}
	go n.sendOne(userID, chartRequest(ntf), html, ntf.Symbol)
}

func chartRequest(ntf notification) chartsend.Request {
	stroke, fill := chartimg.ColorBid, chartimg.FillBid
	if ntf.Side == "ask" {
		stroke, fill = chartimg.ColorAsk, chartimg.FillAsk
	}
	req := chartsend.Request{
		Exchange: ntf.Exchange,
		Market:   ntf.MarketType,
		Symbol:   ntf.Symbol,
		Lines:    []chartimg.PriceLine{{Price: ntf.Price, Color: stroke, BadgeFill: fill, Badge: "$" + formatCompactUSD(ntf.VolumeUSDT)}},
	}
	if ntf.Cluster && ntf.PriceFrom > 0 && ntf.PriceTo > 0 {
		req.Bands = []chartimg.PriceBand{{From: ntf.PriceFrom, To: ntf.PriceTo, Fill: fill}}
	}
	return req
}

func (n *Notifier) sendOne(userID uuid.UUID, req chartsend.Request, html, symbol string) {
	ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
	defer cancel()

	chatID, err := n.recipient.ChatID()
	if err != nil {
		if errors.Is(err, telegram.ErrNotConfigured) {
			return
		}
		slog.Error("density tg: get chat id failed", "user_id", userID, "error", err)
		return
	}
	if err := n.charts.Prepare(req).Send(ctx, chatID, n.prefs.Chart(userID, prefs.ChartDensity), html); err != nil {
		slog.Error("density tg: send failed", "user_id", userID, "symbol", symbol, "error", err)
	}
}

func formatAppearedHTML(ntf notification) string {
	sideIcon := "🟢"
	sideLabel := "покупка"
	if ntf.Side == "ask" {
		sideIcon = "🔴"
		sideLabel = "продажа"
	}
	if ntf.Cluster {
		return fmt.Sprintf(
			"%s <b>Новый %s завал · %s</b> · <b><code>%s</code></b>\n$%s · %sx · %s–%s (%d ур.) · %s%% · %s",
			sideIcon,
			strings.ToLower(clusterNom(ntf.Tier)),
			sideLabel,
			ntf.Symbol,
			formatCompactUSD(ntf.VolumeUSDT),
			formatMultiplier(ntf.Multiplier),
			formatPrice(ntf.PriceFrom),
			formatPrice(ntf.PriceTo),
			ntf.LevelsCount,
			formatDistance(ntf.DistancePercent),
			humanMarket(ntf.Exchange, ntf.MarketType),
		)
	}
	return fmt.Sprintf(
		"%s <b>Новая %s плотность · %s</b> · <b><code>%s</code></b>\n$%s · %sx · %s%% · %s",
		sideIcon,
		tierNom(ntf.Mode, ntf.Tier),
		sideLabel,
		ntf.Symbol,
		formatCompactUSD(ntf.VolumeUSDT),
		formatMultiplier(ntf.Multiplier),
		formatDistance(ntf.DistancePercent),
		humanMarket(ntf.Exchange, ntf.MarketType),
	)
}

func formatSignalHTML(ntf notification) string {
	sideIcon := "🟢"
	sideLabel := "покупка"
	if ntf.Side == "ask" {
		sideIcon = "🔴"
		sideLabel = "продажа"
	}
	title := "Подход к " + tierObl(ntf.Mode, ntf.Tier) + " плотности"
	if ntf.Kind == "erosion" {
		title = "Разъедание " + tierObl(ntf.Mode, ntf.Tier) + " плотности"
	}
	if ntf.Cluster {
		title = "Подход к " + clusterDat(ntf.Tier) + " завалу"
	}
	return fmt.Sprintf(
		"%s <b>%s · %s</b> · <b><code>%s</code></b>\n$%s · %s%% · %s",
		sideIcon,
		title,
		sideLabel,
		ntf.Symbol,
		formatCompactUSD(ntf.VolumeUSDT),
		formatDistance(ntf.DistancePercent),
		humanMarket(ntf.Exchange, ntf.MarketType),
	)
}

func humanMarket(exchange, market string) string {
	return exchange + " " + market
}

const modeLegacy = "legacy"

func tierNom(mode, tier string) string {
	if mode == modeLegacy {
		switch tier {
		case "tier_1":
			return "Средняя"
		case "tier_2":
			return "Большая"
		default:
			return "Базовая"
		}
	}
	switch tier {
	case "tier_1":
		return "Средняя"
	case "tier_2":
		return "Крупная"
	default:
		return "Малая"
	}
}

func clusterNom(tier string) string {
	switch tier {
	case "tier_1":
		return "Средний"
	case "tier_2":
		return "Крупный"
	default:
		return "Малый"
	}
}

func clusterDat(tier string) string {
	switch tier {
	case "tier_1":
		return "среднему"
	case "tier_2":
		return "крупному"
	default:
		return "малому"
	}
}

func formatPrice(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func tierObl(mode, tier string) string {
	if mode == modeLegacy {
		switch tier {
		case "tier_1":
			return "Средней"
		case "tier_2":
			return "Большой"
		default:
			return "Базовой"
		}
	}
	switch tier {
	case "tier_1":
		return "Средней"
	case "tier_2":
		return "Крупной"
	default:
		return "Малой"
	}
}

func formatMultiplier(v float64) string {
	return strconv.FormatFloat(v, 'f', 1, 64)
}

func formatDistance(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, 64)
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
