package uptick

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
	"warden/services/alerts/internal/prefs"
	"warden/services/alerts/internal/telegram"
)

const (
	SubjectPinned = "uptick.pinned.>"
	sendTimeout   = 30 * time.Second
)

type event struct {
	Symbol     string  `json:"symbol"`
	BaseAsset  string  `json:"base_asset"`
	Exchange   string  `json:"exchange"`
	MarketType string  `json:"market_type"`
	Direction  string  `json:"direction"`
	Price      float64 `json:"price"`
	Limit      float64 `json:"limit"`
	WallUSD    float64 `json:"wall_usd"`
	Imb        float64 `json:"imb"`
}

var venueLabels = map[string]string{
	"okx:swap":     "OKX Swap",
	"bybit:linear": "Bybit Linear",
}

func venueLabel(ev event) string {
	if label, ok := venueLabels[ev.Exchange+":"+ev.MarketType]; ok {
		return label
	}
	return ev.Exchange + " " + ev.MarketType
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
	sub, err := n.nc.Subscribe(SubjectPinned, n.handle)
	if err != nil {
		return nil, fmt.Errorf("subscribe %s: %w", SubjectPinned, err)
	}
	slog.Info("uptick tg notifier subscribed", "subject", SubjectPinned)
	return sub, nil
}

func (n *Notifier) handle(msg *nats.Msg) {
	var ev event
	if err := json.Unmarshal(msg.Data, &ev); err != nil {
		slog.Warn("uptick tg: unmarshal failed", "subject", msg.Subject, "error", err)
		return
	}
	if ev.BaseAsset == "" {
		return
	}

	html := formatHTML(ev)

	recipients := n.prefs.UptickRecipients(ev.Exchange+"_"+ev.MarketType, ev.BaseAsset)
	if len(recipients) == 0 {
		return
	}

	marker := chartimg.Marker{Color: chartimg.ColorUp}
	if ev.Direction == "down" {
		marker = chartimg.Marker{Color: chartimg.ColorDown, Above: true}
	}
	photo := n.charts.Prepare(chartsend.Request{
		Exchange: ev.Exchange,
		Market:   ev.MarketType,
		Symbol:   ev.Symbol,
		Markers:  []chartimg.Marker{marker},
	})
	for _, userID := range recipients {
		go n.sendOne(userID, photo, html, ev.Symbol)
	}
}

func (n *Notifier) sendOne(userID uuid.UUID, photo *chartsend.Photo, html, symbol string) {
	ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
	defer cancel()

	chatID, err := n.recipient.ChatID()
	if err != nil {
		if errors.Is(err, telegram.ErrNotConfigured) {
			return
		}
		slog.Error("uptick tg: get chat id failed", "user_id", userID, "error", err)
		return
	}
	if err := photo.Send(ctx, chatID, n.prefs.Chart(userID, prefs.ChartUptick), html); err != nil {
		slog.Error("uptick tg: send failed", "user_id", userID, "symbol", symbol, "error", err)
	}
}

func formatHTML(ev event) string {
	icon := "🟢"
	if ev.Direction == "down" {
		icon = "🔴"
	}
	return fmt.Sprintf(
		"%s <b>Аптик</b> · <b><code>%s</code></b>\nСтена $%s · x%s · %s",
		icon, ev.BaseAsset, formatCompactUSD(ev.WallUSD), strconv.FormatFloat(ev.Imb, 'f', 0, 64), venueLabel(ev),
	)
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
