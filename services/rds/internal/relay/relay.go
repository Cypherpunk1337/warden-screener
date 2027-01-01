package relay

import (
	"encoding/json"
	"log/slog"
	"math"
	"strings"

	"github.com/nats-io/nats.go"
	"warden/services/rds/internal/hub"
	"warden/services/rds/internal/message"
)

type Relay struct {
	nc      *nats.Conn
	hub     *hub.Hub
	density *densityModes
}

func New(nc *nats.Conn, h *hub.Hub) *Relay {
	return &Relay{nc: nc, hub: h, density: newDensityModes()}
}

func (r *Relay) Subscribe() error {
	subjects := []string{
		"density.>",
		"impulse.aggtrade.>",
		"impulse.kline.>",
		"bigtrade.detected.>",
		"level.confirmed.>",
		"level.touch.>",
		"level.broken.>",
		"level.removed.>",
		"trendline.snapshot.>",
		"metrics.ticker.>",
		"metrics.candle.>",
		"funding.updated.>",
		"twap.detected.>",
		"twap.started.>",
		"twap.slice.>",
		"twap.milestone.>",
		"twap.finished.>",
		"twap.terminated.>",
		"twap.error.>",
		"algo.detected.>",
		"algo.updated.>",
		"algo.finished.>",
		"uptick.pinned.>",
		"uptick.wall_gone.>",
		"uptick.released.>",
	}

	for _, subj := range subjects {
		if _, err := r.nc.Subscribe(subj, r.handler); err != nil {
			return err
		}
		slog.Info("subscribed to NATS", "subject", subj)
	}

	if _, err := r.nc.Subscribe("alert.triggered.>", r.alertHandler); err != nil {
		return err
	}
	slog.Info("subscribed to NATS", "subject", "alert.triggered.>")

	if _, err := r.nc.Subscribe("densitynotify.>", r.densityNotifyHandler); err != nil {
		return err
	}
	slog.Info("subscribed to NATS", "subject", "densitynotify.>")

	if _, err := r.nc.Subscribe("customalert.triggered.>", r.customAlertHandler); err != nil {
		return err
	}
	slog.Info("subscribed to NATS", "subject", "customalert.triggered.>")

	if _, err := r.nc.Subscribe("customalert.muted", r.customAlertMutedHandler); err != nil {
		return err
	}
	slog.Info("subscribed to NATS", "subject", "customalert.muted")

	if _, err := r.nc.Subscribe("settings.updated", r.settingsUpdatedHandler); err != nil {
		return err
	}
	slog.Info("subscribed to NATS", "subject", "settings.updated")

	return nil
}

func (r *Relay) handler(msg *nats.Msg) {
	parts := strings.Split(msg.Subject, ".")
	if len(parts) < 4 {
		slog.Warn("invalid NATS subject, expected 4+ parts", "subject", msg.Subject)
		return
	}

	channel := parts[0]
	eventType := parts[1]
	exchange := parts[2]
	marketType := parts[3]

	if channel == "impulse" || channel == "level" || channel == "metrics" || channel == "funding" || channel == "twap" || channel == "uptick" || channel == "bigtrade" {
		channel = parts[0] + "." + parts[1]
		eventType = ""
	}

	var partial struct {
		Symbol    string  `json:"symbol"`
		Timeframe string  `json:"timeframe"`
		BaseAsset string  `json:"base_asset"`
		Coin      string  `json:"coin"`
		TotalNtl  float64 `json:"total_ntl"`
		Notional  float64 `json:"notional"`
		Amount    float64 `json:"amount"`
		MovePct   float64 `json:"move_pct"`
		Distance  float64 `json:"distance_percent"`
		densityState
	}
	if err := json.Unmarshal(msg.Data, &partial); err != nil {
		slog.Warn("unmarshal symbol failed", "subject", msg.Subject, "error", err)
		return
	}
	if partial.BaseAsset == "" && partial.Coin != "" {
		partial.BaseAsset = partial.Coin
	}

	var amount float64
	if parts[0] == "twap" {
		amount = partial.TotalNtl
	}
	var move float64
	if parts[0] == "bigtrade" {
		amount = partial.Notional
		move = math.Abs(partial.MovePct)
	}
	if parts[0] == "algo" {
		amount = partial.Amount
	}
	distance := -1.0
	if parts[0] == "density" && eventType != "disappeared" {
		distance = math.Abs(partial.Distance)
	}
	var density *message.DensityRoute
	if parts[0] == "density" {
		density = r.density.route(partial.key(exchange, marketType, partial.Symbol), eventType, partial.state(exchange, marketType, partial.BaseAsset))
	}

	var timeframe string
	if parts[0] == "level" {
		timeframe = partial.Timeframe
	}

	r.hub.Broadcast(hub.BroadcastMessage{
		Channel:    channel,
		Exchange:   exchange,
		MarketType: marketType,
		Symbol:     partial.Symbol,
		BaseAsset:  partial.BaseAsset,
		EventType:  eventType,
		Timeframe:  timeframe,
		Amount:     amount,
		Move:       move,
		Distance:   distance,
		Density:    density,
		Payload:    msg.Data,
	})
}

func (r *Relay) densityNotifyHandler(msg *nats.Msg) {
	out := message.Outbound{
		Type:    "density.notification",
		Payload: msg.Data,
	}
	data, err := json.Marshal(out)
	if err != nil {
		slog.Error("marshal density notify outbound failed", "error", err)
		return
	}

	r.hub.SendDirect(hub.DirectMessage{
		Payload: data,
	})
}

func (r *Relay) customAlertMutedHandler(msg *nats.Msg) {
	out := message.Outbound{
		Type:    "custom_alert.muted",
		Payload: msg.Data,
	}
	data, err := json.Marshal(out)
	if err != nil {
		slog.Error("marshal custom alert muted outbound failed", "error", err)
		return
	}

	r.hub.SendDirect(hub.DirectMessage{
		Payload: data,
	})
}

func (r *Relay) settingsUpdatedHandler(msg *nats.Msg) {
	data, err := json.Marshal(message.Outbound{
		Type:    "settings.updated",
		Payload: msg.Data,
	})
	if err != nil {
		slog.Error("marshal settings updated outbound failed", "error", err)
		return
	}

	r.hub.SendDirect(hub.DirectMessage{
		Payload: data,
	})
}

func (r *Relay) customAlertHandler(msg *nats.Msg) {
	out := message.Outbound{
		Type:    "custom_alert.triggered",
		Payload: msg.Data,
	}
	data, err := json.Marshal(out)
	if err != nil {
		slog.Error("marshal custom alert outbound failed", "error", err)
		return
	}

	slog.Info("custom alert dispatch", "subject", msg.Subject)
	r.hub.SendDirect(hub.DirectMessage{
		Payload: data,
	})
}

func (r *Relay) alertHandler(msg *nats.Msg) {
	outType := "alert.triggered"
	parts := strings.Split(msg.Subject, ".")
	if len(parts) >= 5 && parts[2] == "trend" {
		outType = "trend_alert.triggered"
	}

	out := message.Outbound{
		Type:    outType,
		Payload: msg.Data,
	}
	data, err := json.Marshal(out)
	if err != nil {
		slog.Error("marshal alert outbound failed", "error", err)
		return
	}

	slog.Info("alert dispatch", "subject", msg.Subject, "type", outType)
	r.hub.SendDirect(hub.DirectMessage{
		Payload: data,
	})
}
