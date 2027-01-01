package custom

import (
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"

	"warden/services/alerts/internal/database"
)

func loadWindowCapture(tb testing.TB) []*nats.Msg {
	tb.Helper()
	dir := os.Getenv("WINDOW_CAPTURE_DIR")
	if dir == "" {
		tb.Skip("WINDOW_CAPTURE_DIR is required")
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		tb.Fatal(err)
	}
	sort.Strings(files)
	if len(files) == 0 {
		tb.Fatal("no captured snapshots")
	}
	msgs := make([]*nats.Msg, 0, len(files))
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			tb.Fatal(err)
		}
		msgs = append(msgs, &nats.Msg{Subject: "metrics.window.capture", Data: data})
	}
	return msgs
}

func benchEngine(tb testing.TB, withRule bool) *Engine {
	limits, err := NewLimits(LimitsConfig{Windows: "15s,1m,5m,15m,30m,1h,2h,4h,6h,12h,24h", ConditionsMax: 100})
	if err != nil {
		tb.Fatal(err)
	}
	e := NewEngine(nil, nil, nil, limits, 120, 0)
	if withRule {
		markets := []string{"binance:futures", "binance:spot", "bybit:linear", "bybit:spot", "gate:futures", "gate:spot", "okx:swap", "okx:spot", "aster:futures", "aster:spot"}
		e.store.Load([]database.CustomAlert{{
			ID: uuid.New(), Markets: markets, Logic: LogicAll, Enabled: true,
			Conditions: []database.CustomCondition{
				{Metric: MetricVolumeUSD, Window: "5m", Op: OpGreater, Value: 1e18},
				{Metric: MetricPriceChangePct, Window: "1m", Op: OpRiseGreater, Value: 1e9},
			},
		}})
	}
	return e
}

func BenchmarkHandleWindow(b *testing.B) {
	msgs := loadWindowCapture(b)
	var bytesTotal int
	for _, m := range msgs {
		bytesTotal += len(m.Data)
	}
	for _, withRule := range []bool{false, true} {
		name := "no_rules"
		if withRule {
			name = "wildcard_rule"
		}
		b.Run(name, func(b *testing.B) {
			e := benchEngine(b, withRule)
			b.SetBytes(int64(bytesTotal))
			b.ReportAllocs()
			for b.Loop() {
				for _, m := range msgs {
					e.handleWindow(m)
				}
			}
		})
	}
}
