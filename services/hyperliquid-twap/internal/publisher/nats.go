package publisher

import (
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/nats-io/nats.go"
)

type TwapEvent struct {
	Exchange    string  `json:"exchange"`
	MarketType  string  `json:"market_type"`
	TwapID      int64   `json:"twap_id"`
	Hash        string  `json:"hash,omitempty"`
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
	Pnl         float64 `json:"pnl,omitempty"`
	StartedAt   int64   `json:"started_at"`
	Milestone   int     `json:"milestone,omitempty"`
	Reason      string  `json:"reason,omitempty"`
	Description string  `json:"description,omitempty"`
	SlicePx     float64 `json:"slice_px,omitempty"`
	SliceSz     float64 `json:"slice_sz,omitempty"`
	SliceTime   int64   `json:"slice_time,omitempty"`
	Ts          int64   `json:"ts"`
}

const (
	KindDetected   = "detected"
	KindStarted    = "started"
	KindSlice      = "slice"
	KindMilestone  = "milestone"
	KindFinished   = "finished"
	KindTerminated = "terminated"
	KindError      = "error"
)

type Publisher struct {
	nc       *nats.Conn
	exchange string
}

func New(nc *nats.Conn, exchange string) *Publisher {
	return &Publisher{nc: nc, exchange: exchange}
}

func (p *Publisher) Publish(kind string, ev TwapEvent) {
	subject := fmt.Sprintf("twap.%s.%s.%s", kind, p.exchange, ev.MarketType)
	data, err := json.Marshal(ev)
	if err != nil {
		slog.Error("publish twap event: marshal failed", "subject", subject, "error", err)
		return
	}
	if err := p.nc.Publish(subject, data); err != nil {
		slog.Error("publish twap event: send failed", "subject", subject, "error", err)
	}
}
