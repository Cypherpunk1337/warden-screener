package publisher

import (
	"encoding/json"
	"log/slog"

	"github.com/nats-io/nats.go"
	"warden/services/algo-detector/internal/detector"
)

type SeriesEvent struct {
	ID            string                 `json:"id"`
	Event         string                 `json:"event"`
	Pattern       string                 `json:"pattern"`
	Symbol        string                 `json:"symbol"`
	BaseAsset     string                 `json:"base_asset"`
	Exchange      string                 `json:"exchange"`
	MarketType    string                 `json:"market_type"`
	Side          string                 `json:"side"`
	IntervalSec   float64                `json:"interval_sec"`
	AvgNotional   float64                `json:"avg_notional"`
	TotalNotional float64                `json:"total_notional"`
	Amount        float64                `json:"amount"`
	PrintsCount   int                    `json:"prints_count"`
	Prints        []detector.SeriesPrint `json:"prints,omitempty"`
	LastPrint     *detector.SeriesPrint  `json:"last_print,omitempty"`
	FirstPrice    float64                `json:"first_price"`
	LastPrice     float64                `json:"last_price"`
	MovePct       float64                `json:"move_pct"`
	StartedAt     int64                  `json:"started_at"`
	DetectedAt    int64                  `json:"detected_at"`
	LastPrintAt   int64                  `json:"last_print_at"`
	Active        bool                   `json:"active"`
}

type Publisher struct {
	nc       *nats.Conn
	detected string
	updated  string
	finished string
}

func New(nc *nats.Conn, exchange, marketType string) *Publisher {
	suffix := "." + exchange + "." + marketType
	return &Publisher{
		nc:       nc,
		detected: "algo.detected" + suffix,
		updated:  "algo.updated" + suffix,
		finished: "algo.finished" + suffix,
	}
}

func (p *Publisher) Detected(event SeriesEvent) {
	event.Event = "detected"
	p.publish(p.detected, event)
}

func (p *Publisher) Updated(event SeriesEvent) {
	event.Event = "updated"
	p.publish(p.updated, event)
}

func (p *Publisher) Finished(event SeriesEvent) {
	event.Event = "finished"
	p.publish(p.finished, event)
}

func (p *Publisher) publish(subject string, event SeriesEvent) {
	data, err := json.Marshal(event)
	if err != nil {
		slog.Error("marshal algo series event failed", "error", err)
		return
	}
	if err := p.nc.Publish(subject, data); err != nil {
		slog.Error("publish algo series event failed", "subject", subject, "error", err)
	}
}
