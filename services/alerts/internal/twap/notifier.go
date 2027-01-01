package twap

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

	"warden/services/alerts/internal/prefs"
	"warden/services/alerts/internal/telegram"
)

const (
	SubjectAll  = "twap.>"
	sendTimeout = 30 * time.Second
)

type event struct {
	Exchange    string  `json:"exchange"`
	MarketType  string  `json:"market_type"`
	TwapID      int64   `json:"twap_id"`
	User        string  `json:"user"`
	Coin        string  `json:"coin"`
	Side        string  `json:"side"`
	Sz          float64 `json:"sz"`
	ExecutedSz  float64 `json:"executed_sz"`
	ExecutedNtl float64 `json:"executed_ntl"`
	TotalNtl    float64 `json:"total_ntl"`
	Minutes     int     `json:"minutes"`
	Randomize   bool    `json:"randomize"`
	ReduceOnly  bool    `json:"reduce_only"`
	Pnl         float64 `json:"pnl"`
	Milestone   int     `json:"milestone,omitempty"`
	Reason      string  `json:"reason,omitempty"`
	Description string  `json:"description,omitempty"`
}

type Notifier struct {
	nc        *nats.Conn
	prefs     *prefs.Cache
	bot       *telegram.Bot
	recipient *telegram.Recipient
}

func NewNotifier(nc *nats.Conn, prefs *prefs.Cache, bot *telegram.Bot, recipient *telegram.Recipient) *Notifier {
	return &Notifier{nc: nc, prefs: prefs, bot: bot, recipient: recipient}
}

func (n *Notifier) Subscribe() (*nats.Subscription, error) {
	if n.bot == nil || n.recipient == nil {
		return nil, errors.New("telegram bot or auth client not configured")
	}
	sub, err := n.nc.Subscribe(SubjectAll, n.handle)
	if err != nil {
		return nil, fmt.Errorf("subscribe %s: %w", SubjectAll, err)
	}
	slog.Info("twap tg notifier subscribed", "subject", SubjectAll)
	return sub, nil
}

func parseKind(subject string) string {
	parts := strings.SplitN(subject, ".", 3)
	if len(parts) < 2 {
		return ""
	}
	return parts[1]
}

func (n *Notifier) handle(msg *nats.Msg) {
	kind := parseKind(msg.Subject)
	switch kind {
	case "started", "milestone", "finished", "terminated":
	default:
		return
	}

	var ev event
	if err := json.Unmarshal(msg.Data, &ev); err != nil {
		slog.Warn("twap tg: unmarshal failed", "subject", msg.Subject, "error", err)
		return
	}
	if ev.TotalNtl <= 0 {
		return
	}

	html := formatHTML(kind, ev)
	if html == "" {
		return
	}

	recipients := n.prefs.TwapRecipients(ev.TotalNtl)
	if len(recipients) == 0 {
		return
	}

	for _, userID := range recipients {
		go n.sendOne(userID, html, ev.TwapID, kind)
	}
}

func (n *Notifier) sendOne(userID uuid.UUID, html string, twapID int64, kind string) {
	ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
	defer cancel()

	chatID, err := n.recipient.ChatID()
	if err != nil {
		if errors.Is(err, telegram.ErrNotConfigured) {
			return
		}
		slog.Error("twap tg: get chat id failed", "user_id", userID, "error", err)
		return
	}
	if err := n.bot.SendHTML(ctx, chatID, html); err != nil {
		slog.Error("twap tg: send failed", "user_id", userID, "twap_id", twapID, "kind", kind, "error", err)
	}
}

func sideLabelIcon(side string) (string, string) {
	if side == "sell" || side == "A" {
		return "SELL", "🔴"
	}
	return "BUY", "🟢"
}

func formatHTML(kind string, ev event) string {
	sideLabel, sideIcon := sideLabelIcon(ev.Side)
	switch kind {
	case "started":
		return fmt.Sprintf(
			"%s <b>TWAP запущен</b> · <b><code>%s</code></b> %s%s\nОбъём: $%s · длительность: %dм\nКошелёк: %s\nPNL: %s",
			sideIcon, ev.Coin, sideLabel, formatOrderTags(ev.Randomize, ev.ReduceOnly),
			formatCompactUSD(ev.TotalNtl), ev.Minutes,
			formatAddressLink(ev.User),
			formatPnl(ev.Pnl),
		)
	case "milestone":
		return fmt.Sprintf(
			"📊 <b>TWAP %d%%</b> · <b><code>%s</code></b> %s\nИсполнено: $%s из $%s",
			ev.Milestone, ev.Coin, sideLabel, formatCompactUSD(ev.ExecutedNtl), formatCompactUSD(ev.TotalNtl),
		)
	case "finished":
		return fmt.Sprintf(
			"✅ <b>TWAP завершён</b> · <b><code>%s</code></b> %s\nИсполнено: $%s из $%s",
			ev.Coin, sideLabel, formatCompactUSD(ev.ExecutedNtl), formatCompactUSD(ev.TotalNtl),
		)
	case "terminated":
		reason := ev.Reason
		if ev.Description != "" {
			if reason != "" {
				reason += ": "
			}
			reason += ev.Description
		}
		if reason == "" {
			reason = "—"
		}
		return fmt.Sprintf(
			"⛔ <b>TWAP прерван</b> · <b><code>%s</code></b> %s\nИсполнено: $%s из $%s · причина: %s",
			ev.Coin, sideLabel, formatCompactUSD(ev.ExecutedNtl), formatCompactUSD(ev.TotalNtl), reason,
		)
	}
	return ""
}

func formatOrderTags(randomize, reduceOnly bool) string {
	switch {
	case randomize && reduceOnly:
		return " [Random + Reduce-only]"
	case randomize:
		return " [Random]"
	case reduceOnly:
		return " [Reduce-only]"
	default:
		return " [Fixed]"
	}
}

func formatAddressLink(addr string) string {
	if addr == "" {
		return "—"
	}
	short := addr
	if len(addr) >= 10 {
		short = addr[:6] + "…" + addr[len(addr)-4:]
	}
	return fmt.Sprintf(`<a href="https://hypurrscan.io/address/%s">%s</a>`, addr, short)
}

func formatPnl(v float64) string {
	if v == 0 {
		return "—"
	}
	sign := "+"
	abs := v
	if v < 0 {
		sign = "-"
		abs = -v
	}
	return sign + "$" + formatCompactUSD(abs)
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
