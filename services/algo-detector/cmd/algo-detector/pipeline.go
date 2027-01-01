package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"github.com/nats-io/nats.go"
	"warden/services/algo-detector/internal/config"
	"warden/services/algo-detector/internal/database"
	"warden/services/algo-detector/internal/detector"
	"warden/services/algo-detector/internal/publisher"
	"warden/services/algo-detector/internal/symbols"
)

const (
	patternPrints = "p"
	patternGaps   = "g"
)

type pipeline struct {
	cfg     config.Config
	store   *symbols.Store
	queue   *seriesWriteQueue
	pub     *publisher.Publisher
	merger  *detector.Merger
	series  *detector.SeriesDetector
	gaps    *detector.GapDetector
	ignored map[string]struct{}

	detectedCount atomic.Int64
	finishedCount atomic.Int64
	printsCount   atomic.Int64
}

func newPipeline(ctx context.Context, cfg config.Config, nc *nats.Conn, queue *seriesWriteQueue, store *symbols.Store) *pipeline {
	p := &pipeline{
		cfg:     cfg,
		store:   store,
		queue:   queue,
		pub:     publisher.New(nc, cfg.Exchange, cfg.MarketType),
		ignored: parseIgnored(cfg.IgnoredBaseAssets),
	}

	p.series = detector.NewSeriesDetector(detector.SeriesConfig{
		VolumeTolerance:      cfg.VolumeTolerance,
		MaxCV:                cfg.MaxCV,
		MinPrints:            cfg.MinPrints,
		MinIntervalSec:       cfg.MinIntervalSec,
		MaxIntervalSec:       cfg.MaxIntervalSec,
		MinPrintNotional:     cfg.MinPrintNotional,
		FinishFactor:         cfg.FinishFactor,
		MaxSkippedTicks:      cfg.MaxSkippedTicks,
		StatsWindow:          cfg.StatsWindow,
		MaxPrintsStored:      cfg.MaxPrintsStored,
		MaxCandidatesPerKey:  cfg.MaxCandidatesPerKey,
		MaxIntervalDeviation: cfg.MaxIntervalDeviation,
	}, p.detectedHandler(patternPrints), p.updatedHandler(patternPrints), p.finishedHandler(patternPrints))

	p.gaps = detector.NewGapDetector(detector.GapConfig{
		VolumeTolerance:     cfg.GapVolumeTolerance,
		MinPrints:           cfg.GapMinPrints,
		MinUnitSec:          cfg.GapMinUnitSec,
		MaxUnitSec:          cfg.GapMaxUnitSec,
		MaxGapTicks:         cfg.GapMaxGapTicks,
		MaxGapSec:           cfg.GapMaxGapSec,
		MaxResidual:         cfg.GapMaxResidual,
		MinSkipShare:        cfg.GapMinSkipShare,
		MinStepShare:        cfg.GapMinStepShare,
		MinPrintNotional:    cfg.MinPrintNotional,
		StatsWindow:         cfg.StatsWindow,
		MaxPrintsStored:     cfg.MaxPrintsStored,
		MaxCandidatesPerKey: cfg.MaxCandidatesPerKey,
	}, p.detectedHandler(patternGaps), p.updatedHandler(patternGaps), p.finishedHandler(patternGaps))

	p.merger = detector.NewMerger(time.Duration(cfg.MergeWindowMs)*time.Millisecond, p.onPrint)

	go p.runMergeFlush(ctx)
	go p.runSweep(ctx)
	if cfg.CalibrationLog {
		go p.runCalibrationLog(ctx)
	}

	return p
}

func (p *pipeline) onTrade(symbol string, price, qty float64, isBuy bool, ts time.Time, firstTradeID, lastTradeID int64) {
	p.merger.Add(symbol, price, qty, isBuy, ts, firstTradeID, lastTradeID)
}

func (p *pipeline) onPrint(print detector.Print) {
	sym, ok := p.store.Get(print.Symbol)
	if !ok {
		return
	}
	if _, skip := p.ignored[sym.BaseAsset]; skip {
		return
	}
	p.printsCount.Add(1)
	p.series.Add(print)
	p.gaps.Add(print)
}

func (p *pipeline) detectedHandler(pattern string) func(detector.Series) {
	return func(series detector.Series) { p.onDetected(pattern, series) }
}

func (p *pipeline) updatedHandler(pattern string) func(detector.Series) {
	return func(series detector.Series) { p.onUpdated(pattern, series) }
}

func (p *pipeline) finishedHandler(pattern string) func(detector.Series) {
	return func(series detector.Series) { p.onFinished(pattern, series) }
}

func (p *pipeline) onDetected(pattern string, series detector.Series) {
	p.detectedCount.Add(1)
	event := p.event(pattern, series)
	event.Prints = series.Prints
	p.pub.Detected(event)
	p.queue.enqueue(p.row(pattern, series, nil))

	if p.cfg.CalibrationLog {
		slog.Info("algo series detected",
			"pattern", pattern,
			"symbol", series.Symbol,
			"side", series.Side,
			"interval_sec", series.IntervalSec,
			"avg_notional", series.AvgNotional,
			"prints", series.PrintsCount,
		)
	}
}

func (p *pipeline) onUpdated(pattern string, series detector.Series) {
	event := p.event(pattern, series)
	last := series.LastPrint
	event.LastPrint = &last
	p.pub.Updated(event)
}

func (p *pipeline) onFinished(pattern string, series detector.Series) {
	p.finishedCount.Add(1)
	event := p.event(pattern, series)
	last := series.LastPrint
	event.LastPrint = &last
	p.pub.Finished(event)

	finishedAt := series.LastPrintAt
	p.queue.enqueue(p.row(pattern, series, &finishedAt))

	if p.cfg.CalibrationLog {
		slog.Info("algo series finished",
			"pattern", pattern,
			"symbol", series.Symbol,
			"side", series.Side,
			"interval_sec", series.IntervalSec,
			"avg_notional", series.AvgNotional,
			"total_notional", series.TotalNotional,
			"prints", series.PrintsCount,
			"duration_sec", series.LastPrintAt.Sub(series.StartedAt).Seconds(),
		)
	}
}

func (p *pipeline) event(pattern string, series detector.Series) publisher.SeriesEvent {
	return publisher.SeriesEvent{
		ID:            p.seriesID(series),
		Pattern:       pattern,
		Symbol:        series.Symbol,
		BaseAsset:     p.baseAsset(series.Symbol),
		Exchange:      p.cfg.Exchange,
		MarketType:    p.cfg.MarketType,
		Side:          series.Side,
		IntervalSec:   series.IntervalSec,
		AvgNotional:   series.AvgNotional,
		TotalNotional: series.TotalNotional,
		Amount:        series.AvgNotional,
		PrintsCount:   series.PrintsCount,
		FirstPrice:    series.FirstPrice,
		LastPrice:     series.LastPrice,
		MovePct:       series.MovePct,
		StartedAt:     series.StartedAt.UnixMilli(),
		DetectedAt:    series.DetectedAt.UnixMilli(),
		LastPrintAt:   series.LastPrintAt.UnixMilli(),
		Active:        series.Active,
	}
}

func (p *pipeline) row(pattern string, series detector.Series, finishedAt *time.Time) database.Series {
	detectedAt := series.DetectedAt
	prints, err := json.Marshal(series.Prints)
	if err != nil {
		slog.Error("marshal algo series prints failed", "error", err)
		prints = nil
	}

	return database.Series{
		SeriesID:      p.seriesID(series),
		Pattern:       pattern,
		BaseAsset:     p.baseAsset(series.Symbol),
		Symbol:        series.Symbol,
		Exchange:      p.cfg.Exchange,
		MarketType:    p.cfg.MarketType,
		Side:          series.Side,
		IntervalSec:   series.IntervalSec,
		AvgNotional:   series.AvgNotional,
		TotalNotional: series.TotalNotional,
		PrintsCount:   series.PrintsCount,
		FirstPrice:    series.FirstPrice,
		LastPrice:     series.LastPrice,
		MovePct:       series.MovePct,
		StartedAt:     series.StartedAt,
		DetectedAt:    &detectedAt,
		LastPrintAt:   series.LastPrintAt,
		FinishedAt:    finishedAt,
		Prints:        prints,
	}
}

func (p *pipeline) seriesID(series detector.Series) string {
	return p.cfg.Exchange + ":" + p.cfg.MarketType + ":" + series.ID
}

func (p *pipeline) baseAsset(symbol string) string {
	sym, ok := p.store.Get(symbol)
	if !ok {
		return ""
	}
	return sym.BaseAsset
}

func (p *pipeline) runMergeFlush(ctx context.Context) {
	ticker := time.NewTicker(time.Duration(p.cfg.MergeFlushMs) * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			p.merger.Flush(now)
		}
	}
}

func (p *pipeline) runSweep(ctx context.Context) {
	ticker := time.NewTicker(time.Duration(p.cfg.SweepIntervalMs) * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			p.series.Sweep(now)
			p.gaps.Sweep(now)
		}
	}
}

func (p *pipeline) runCalibrationLog(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			slog.Info("algo calibration",
				"exchange", p.cfg.Exchange,
				"market_type", p.cfg.MarketType,
				"prints_per_min", p.printsCount.Swap(0),
				"detected_per_min", p.detectedCount.Swap(0),
				"finished_per_min", p.finishedCount.Swap(0),
			)
		}
	}
}

func parseIgnored(raw string) map[string]struct{} {
	ignored := make(map[string]struct{})
	for _, asset := range strings.Split(raw, ",") {
		trimmed := strings.ToUpper(strings.TrimSpace(asset))
		if trimmed == "" {
			continue
		}
		ignored[trimmed] = struct{}{}
	}
	return ignored
}
