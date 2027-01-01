package main

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"warden/services/metrics/internal/database"
)

type candleMetricsBuffer struct {
	repo       *database.MetricsRepo
	exchange   string
	marketType string

	mu      sync.Mutex
	pending map[string]database.CandleMetric
}

func newCandleMetricsBuffer(repo *database.MetricsRepo, exchange, marketType string) *candleMetricsBuffer {
	return &candleMetricsBuffer{
		repo:       repo,
		exchange:   exchange,
		marketType: marketType,
		pending:    make(map[string]database.CandleMetric),
	}
}

func (b *candleMetricsBuffer) set(row database.CandleMetric) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if prev, ok := b.pending[row.Symbol]; ok {
		row.NATR = coalesceFloat(row.NATR, prev.NATR)
		row.NATR1m30 = coalesceFloat(row.NATR1m30, prev.NATR1m30)
		row.NATR5m14 = coalesceFloat(row.NATR5m14, prev.NATR5m14)
		row.Correlation = coalesceFloat(row.Correlation, prev.Correlation)
		row.Range5m = coalesceFloat(row.Range5m, prev.Range5m)
	}
	b.pending[row.Symbol] = row
}

func (b *candleMetricsBuffer) take() []database.CandleMetric {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.pending) == 0 {
		return nil
	}
	rows := make([]database.CandleMetric, 0, len(b.pending))
	for _, row := range b.pending {
		rows = append(rows, row)
	}
	b.pending = make(map[string]database.CandleMetric, len(b.pending))
	return rows
}

func (b *candleMetricsBuffer) restore(rows []database.CandleMetric) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, row := range rows {
		if newer, ok := b.pending[row.Symbol]; ok {
			newer.NATR = coalesceFloat(newer.NATR, row.NATR)
			newer.NATR1m30 = coalesceFloat(newer.NATR1m30, row.NATR1m30)
			newer.NATR5m14 = coalesceFloat(newer.NATR5m14, row.NATR5m14)
			newer.Correlation = coalesceFloat(newer.Correlation, row.Correlation)
			newer.Range5m = coalesceFloat(newer.Range5m, row.Range5m)
			b.pending[row.Symbol] = newer
			continue
		}
		b.pending[row.Symbol] = row
	}
}

func (b *candleMetricsBuffer) flush(ctx context.Context) {
	rows := b.take()
	if len(rows) == 0 {
		return
	}
	if err := b.repo.UpsertCandleMetricsBatch(ctx, b.exchange, b.marketType, rows); err != nil {
		slog.Error("upsert candle metrics failed", "symbols", len(rows), "error", err)
		b.restore(rows)
	}
}

func (b *candleMetricsBuffer) flushLoop(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			flushCtx, cancel := context.WithTimeout(context.Background(), interval)
			b.flush(flushCtx)
			cancel()
			return
		case <-ticker.C:
			b.flush(ctx)
		}
	}
}

func coalesceFloat(value, fallback *float64) *float64 {
	if value != nil {
		return value
	}
	return fallback
}
