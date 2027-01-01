package window

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/nats-io/nats.go"
)

type SymbolItem struct {
	Symbol        string
	BaseAsset     string
	Price         float64
	Windows       []Values
	Volume24hUSDT *float64
	Change24hPct  *float64
	NATR          *float64
	NATR1m30      *float64
	NATR5m14      *float64
	Correlation   *float64
	FundingRate   *float64
}

type SymbolExtras struct {
	Volume24hUSDT *float64
	Change24hPct  *float64
	NATR          *float64
	NATR1m30      *float64
	NATR5m14      *float64
	Correlation   *float64
	FundingRate   *float64
}

type Publisher struct {
	nc             *nats.Conn
	subject        string
	exchange       string
	marketType     string
	aggregator     *Aggregator
	windowKeys     []string
	windowOrder    []int
	windowEnabled  []bool
	envelopePrefix string
	baseAsset      func(symbol string) string
	extras         func(symbol string) SymbolExtras
	batchSize      int

	snapshot []SymbolSnapshot
	items    []SymbolItem
	buf      []byte
}

func NewPublisher(
	nc *nats.Conn,
	exchange, marketType string,
	aggregator *Aggregator,
	windowSeconds []int,
	baseAsset func(symbol string) string,
	extras func(symbol string) SymbolExtras,
	batchSize int,
) *Publisher {
	windowKeys := make([]string, len(windowSeconds))
	windowOrder := make([]int, len(windowSeconds))
	for i, seconds := range windowSeconds {
		windowKeys[i] = FormatWindow(seconds)
		windowOrder[i] = i
	}
	sort.Slice(windowOrder, func(x, y int) bool {
		return windowKeys[windowOrder[x]] < windowKeys[windowOrder[y]]
	})
	for i, key := range windowKeys {
		windowKeys[i] = `"` + key + `":`
	}

	prefix := append([]byte(`{"exchange":`), appendJSONString(nil, exchange)...)
	prefix = append(prefix, `,"market_type":`...)
	prefix = appendJSONString(prefix, marketType)
	prefix = append(prefix, `,"ts":`...)

	return &Publisher{
		nc:             nc,
		subject:        fmt.Sprintf("metrics.window.%s.%s", exchange, marketType),
		exchange:       exchange,
		marketType:     marketType,
		aggregator:     aggregator,
		windowKeys:     windowKeys,
		windowOrder:    windowOrder,
		envelopePrefix: string(prefix),
		baseAsset:      baseAsset,
		extras:         extras,
		batchSize:      batchSize,
	}
}

func (p *Publisher) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	prune := time.NewTicker(5 * time.Minute)
	defer prune.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-prune.C:
			p.aggregator.PruneStale(time.Now(), time.Hour)
		case <-ticker.C:
			p.publish(time.Now())
		}
	}
}

func (p *Publisher) publish(now time.Time) {
	p.items = p.collectItems(now, p.items[:0])
	for start := 0; start < len(p.items); start += p.batchSize {
		end := start + p.batchSize
		if end > len(p.items) {
			end = len(p.items)
		}
		p.send(p.items[start:end], now)
	}
}

func (p *Publisher) collectItems(now time.Time, dst []SymbolItem) []SymbolItem {
	p.windowEnabled = p.aggregator.EnabledWindows()
	p.snapshot = p.aggregator.Snapshot(now, p.snapshot[:0])
	for i := range p.snapshot {
		entry := &p.snapshot[i]
		extras := p.extras(entry.Symbol)
		dst = append(dst, SymbolItem{
			Symbol:        entry.Symbol,
			BaseAsset:     p.baseAsset(entry.Symbol),
			Price:         entry.Price,
			Windows:       entry.Values,
			Volume24hUSDT: extras.Volume24hUSDT,
			Change24hPct:  extras.Change24hPct,
			NATR:          extras.NATR,
			NATR1m30:      extras.NATR1m30,
			NATR5m14:      extras.NATR5m14,
			Correlation:   extras.Correlation,
			FundingRate:   extras.FundingRate,
		})
	}
	return dst
}

func (p *Publisher) marshalBatch(items []SymbolItem, now time.Time) ([]byte, error) {
	buf, err := p.appendSnapshot(p.buf[:0], items, now.UnixMilli())
	if err != nil {
		return nil, err
	}
	p.buf = buf
	return buf, nil
}

func (p *Publisher) send(items []SymbolItem, now time.Time) {
	data, err := p.marshalBatch(items, now)
	if err != nil {
		slog.Error("marshal window snapshot failed", "error", err)
		return
	}
	if err := p.nc.Publish(p.subject, data); err != nil {
		slog.Error("publish window snapshot failed", "subject", p.subject, "error", err)
	}
}

func FormatWindow(seconds int) string {
	if seconds%3600 == 0 {
		return strconv.Itoa(seconds/3600) + "h"
	}
	if seconds%60 == 0 {
		return strconv.Itoa(seconds/60) + "m"
	}
	return strconv.Itoa(seconds) + "s"
}

const SubjectWindowDemand = "metrics.internal.window.demand"

func ParseWindow(raw string) (int, error) {
	return parseWindow(raw)
}

func ParseWindows(raw string) ([]int, error) {
	var out []int
	for _, part := range splitAndTrim(raw) {
		seconds, err := parseWindow(part)
		if err != nil {
			return nil, err
		}
		out = append(out, seconds)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no windows configured")
	}
	return out, nil
}

func parseWindow(raw string) (int, error) {
	if len(raw) < 2 {
		return 0, fmt.Errorf("invalid window %q", raw)
	}
	unit := raw[len(raw)-1]
	value, err := strconv.Atoi(raw[:len(raw)-1])
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("invalid window %q", raw)
	}
	switch unit {
	case 's':
		return value, nil
	case 'm':
		return value * 60, nil
	case 'h':
		return value * 3600, nil
	}
	return 0, fmt.Errorf("invalid window unit in %q", raw)
}

func splitAndTrim(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
