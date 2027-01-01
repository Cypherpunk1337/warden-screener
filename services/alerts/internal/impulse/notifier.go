package impulse

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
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
	SubjectAggtradeAll = "impulse.aggtrade.>"
	SubjectKlineAll    = "impulse.kline.>"
	sendTimeout        = 30 * time.Second
)

type aggtradeEvent struct {
	Symbol          string  `json:"symbol"`
	BaseAsset       string  `json:"base_asset"`
	Exchange        string  `json:"exchange"`
	MarketType      string  `json:"market_type"`
	Direction       string  `json:"direction"`
	BasePrice       float64 `json:"base_price"`
	Price           float64 `json:"price"`
	Distance        float64 `json:"distance"`
	Timestamp       int64   `json:"timestamp"`
	TotalBuyVolume  float64 `json:"total_buy_volume"`
	TotalSellVolume float64 `json:"total_sell_volume"`
	NetVolume       float64 `json:"net_volume"`
	TradesCount     int     `json:"trades_count"`
}

type klineEvent struct {
	Symbol     string  `json:"symbol"`
	BaseAsset  string  `json:"base_asset"`
	Exchange   string  `json:"exchange"`
	MarketType string  `json:"market_type"`
	Direction  string  `json:"direction"`
	Percent    float64 `json:"percent"`
	Interval   string  `json:"interval"`
	Timestamp  int64   `json:"timestamp"`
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

func (n *Notifier) Subscribe() ([]*nats.Subscription, error) {
	if n.bot == nil || n.recipient == nil {
		return nil, errors.New("telegram bot or auth client not configured")
	}
	aggSub, err := n.nc.Subscribe(SubjectAggtradeAll, n.handleAggtrade)
	if err != nil {
		return nil, fmt.Errorf("subscribe %s: %w", SubjectAggtradeAll, err)
	}
	klineSub, err := n.nc.Subscribe(SubjectKlineAll, n.handleKline)
	if err != nil {
		aggSub.Unsubscribe()
		return nil, fmt.Errorf("subscribe %s: %w", SubjectKlineAll, err)
	}
	slog.Info("impulse tg notifier subscribed", "aggtrade", SubjectAggtradeAll, "kline", SubjectKlineAll)
	return []*nats.Subscription{aggSub, klineSub}, nil
}

func exchangeColumnFor(exchange, market string) string {
	switch {
	case exchange == "binance" && market == "futures":
		return "binance_futures"
	case exchange == "bybit" && market == "linear":
		return "bybit_linear"
	case exchange == "okx" && market == "swap":
		return "okx_swap"
	case exchange == "binance" && market == "spot":
		return "binance_spot"
	case exchange == "bybit" && market == "spot":
		return "bybit_spot"
	case exchange == "okx" && market == "spot":
		return "okx_spot"
	case exchange == "gate" && market == "futures":
		return "gate_futures"
	case exchange == "gate" && market == "spot":
		return "gate_spot"
	case exchange == "aster" && market == "futures":
		return "aster_futures"
	case exchange == "aster" && market == "spot":
		return "aster_spot"
	case exchange == "bitget" && market == "futures":
		return "bitget_futures"
	case exchange == "bitget" && market == "spot":
		return "bitget_spot"
	case exchange == "kucoin" && market == "futures":
		return "kucoin_futures"
	case exchange == "kucoin" && market == "spot":
		return "kucoin_spot"
	case exchange == "hyperliquid" && market == "futures":
		return "hyperliquid_futures"
	}
	return ""
}

func (n *Notifier) handleAggtrade(msg *nats.Msg) {
	var ev aggtradeEvent
	if err := json.Unmarshal(msg.Data, &ev); err != nil {
		slog.Warn("impulse tg: unmarshal aggtrade failed", "subject", msg.Subject, "error", err)
		return
	}
	column := exchangeColumnFor(ev.Exchange, ev.MarketType)
	if column == "" {
		return
	}

	recipients := n.prefs.AggtradeRecipients(prefs.AggtradeEvent{
		Exchange:   column,
		BaseAsset:  ev.BaseAsset,
		NetVolume:  ev.NetVolume,
		BuyVolume:  ev.TotalBuyVolume,
		SellVolume: ev.TotalSellVolume,
		Percent:    math.Abs(ev.Distance),
		Trades:     ev.TradesCount,
	})
	if len(recipients) == 0 {
		return
	}

	photo := n.charts.Prepare(chartsend.Request{
		Exchange: ev.Exchange,
		Market:   ev.MarketType,
		Symbol:   ev.Symbol,
		Markers:  []chartimg.Marker{impulseMarker(ev.Direction, ev.Distance, ev.Timestamp)},
	})
	html := formatAggtradeHTML(ev)
	for _, userID := range recipients {
		go n.sendOne(userID, photo, html, "aggtrade", ev.Symbol)
	}
}

func (n *Notifier) handleKline(msg *nats.Msg) {
	var ev klineEvent
	if err := json.Unmarshal(msg.Data, &ev); err != nil {
		slog.Warn("impulse tg: unmarshal kline failed", "subject", msg.Subject, "error", err)
		return
	}
	column := exchangeColumnFor(ev.Exchange, ev.MarketType)
	if column == "" {
		return
	}
	var intervalTable string
	switch ev.Interval {
	case "1m":
		intervalTable = "kline_1m"
	case "5m":
		intervalTable = "kline_5m"
	default:
		return
	}

	recipients := n.prefs.KlineRecipients(intervalTable, column, ev.BaseAsset)
	if len(recipients) == 0 {
		return
	}

	photo := n.charts.Prepare(chartsend.Request{
		Exchange: ev.Exchange,
		Market:   ev.MarketType,
		Symbol:   ev.Symbol,
		Interval: ev.Interval,
		Markers:  []chartimg.Marker{impulseMarker(ev.Direction, ev.Percent, ev.Timestamp-1)},
	})
	html := formatKlineHTML(ev)
	for _, userID := range recipients {
		go n.sendOne(userID, photo, html, "kline_"+ev.Interval, ev.Symbol)
	}
}

func (n *Notifier) sendOne(userID uuid.UUID, photo *chartsend.Photo, html, kind, symbol string) {
	ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
	defer cancel()

	chatID, err := n.recipient.ChatID()
	if err != nil {
		if errors.Is(err, telegram.ErrNotConfigured) {
			return
		}
		slog.Error("impulse tg: get chat id failed", "user_id", userID, "error", err)
		return
	}
	if err := photo.Send(ctx, chatID, n.prefs.Chart(userID, kind), html); err != nil {
		slog.Error("impulse tg: send failed", "user_id", userID, "kind", kind, "symbol", symbol, "error", err)
	}
}

func isDownDirection(direction string) bool {
	return direction == "down" || direction == "sell" || direction == "short"
}

func directionIcon(direction string) string {
	if isDownDirection(direction) {
		return "🔴"
	}
	return "🟢"
}

func impulseMarker(direction string, percent float64, timestampMs int64) chartimg.Marker {
	magnitude := formatPercent(math.Abs(percent)) + "%"
	if isDownDirection(direction) {
		return chartimg.Marker{OpenTime: timestampMs, Above: true, Color: chartimg.ColorDown, Text: "-" + magnitude}
	}
	return chartimg.Marker{OpenTime: timestampMs, Color: chartimg.ColorUp, Text: "+" + magnitude}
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

func formatAggtradeHTML(ev aggtradeEvent) string {
	return fmt.Sprintf(
		"%s <b>Импульс 1с</b> · <b><code>%s</code></b>\nNet volume: $%s · движение: %s%% · %s",
		directionIcon(ev.Direction),
		ev.Symbol,
		formatCompactUSD(ev.NetVolume),
		formatPercent(ev.Distance),
		humanMarket(ev.Exchange, ev.MarketType),
	)
}

func formatKlineHTML(ev klineEvent) string {
	return fmt.Sprintf(
		"%s <b>Импульс свечи %s</b> · <b><code>%s</code></b>\nДвижение: %s%% · %s",
		directionIcon(ev.Direction),
		ev.Interval,
		ev.Symbol,
		formatPercent(ev.Percent),
		humanMarket(ev.Exchange, ev.MarketType),
	)
}

func formatPercent(v float64) string {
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
