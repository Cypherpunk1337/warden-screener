package main

import (
	"context"
	"log/slog"
	"sort"
	"sync"
	"time"

	"warden/services/algo-detector/internal/database"
)

type seriesWriteQueue struct {
	repo *database.SeriesRepo

	mu      sync.Mutex
	pending map[string]database.Series
}

func newSeriesWriteQueue(repo *database.SeriesRepo) *seriesWriteQueue {
	return &seriesWriteQueue{
		repo:    repo,
		pending: make(map[string]database.Series),
	}
}

func (q *seriesWriteQueue) enqueue(row database.Series) {
	q.mu.Lock()
	q.pending[row.SeriesID] = row
	q.mu.Unlock()
}

func (q *seriesWriteQueue) run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			q.flush(context.Background())
			return
		case <-ticker.C:
			q.flush(ctx)
		}
	}
}

func (q *seriesWriteQueue) flush(ctx context.Context) {
	q.mu.Lock()
	if len(q.pending) == 0 {
		q.mu.Unlock()
		return
	}
	rows := make([]database.Series, 0, len(q.pending))
	for _, row := range q.pending {
		rows = append(rows, row)
	}
	q.pending = make(map[string]database.Series)
	q.mu.Unlock()

	sort.Slice(rows, func(i, j int) bool { return rows[i].SeriesID < rows[j].SeriesID })

	if err := q.repo.UpsertBatch(ctx, rows); err != nil {
		slog.Error("flush algo series failed", "rows", len(rows), "error", err)
	}
}
