package detector

import (
	"fmt"
	"math"
	"sync"
	"time"
)

type GapConfig struct {
	VolumeTolerance     float64
	MinPrints           int
	MinUnitSec          float64
	MaxUnitSec          float64
	MaxGapTicks         int
	MaxGapSec           float64
	MaxResidual         float64
	MinSkipShare        float64
	MinStepShare        float64
	MinPrintNotional    float64
	StatsWindow         int
	MaxPrintsStored     int
	MaxCandidatesPerKey int
}

type gapCandidate struct {
	id            string
	symbol        string
	side          string
	prints        []SeriesPrint
	stored        int
	gaps          []float64
	unit          float64
	confirmed     bool
	detectedAt    time.Time
	firstPrice    float64
	totalNotional float64
}

type GapDetector struct {
	mu         sync.Mutex
	cfg        GapConfig
	seq        uint64
	buf        []float64
	candidates map[string][]*gapCandidate
	onDetected func(Series)
	onUpdated  func(Series)
	onFinished func(Series)
}

func NewGapDetector(cfg GapConfig, onDetected, onUpdated, onFinished func(Series)) *GapDetector {
	return &GapDetector{
		cfg:        cfg,
		candidates: make(map[string][]*gapCandidate),
		onDetected: onDetected,
		onUpdated:  onUpdated,
		onFinished: onFinished,
	}
}

func (d *GapDetector) Add(print Print) {
	if print.Notional < d.cfg.MinPrintNotional {
		return
	}

	key := print.Symbol + "|" + print.Side

	d.mu.Lock()
	list := d.candidates[key]

	var best *gapCandidate
	bestUnit := 0.0
	bestScore := math.MaxFloat64
	for _, c := range list {
		if best != nil && best.confirmed && !c.confirmed {
			continue
		}
		unit, score, ok := d.score(c, print)
		if !ok {
			continue
		}
		if best == nil || c.confirmed != best.confirmed || score < bestScore {
			best = c
			bestUnit = unit
			bestScore = score
		}
	}

	var detected, updated *Series
	if best != nil {
		detected, updated = d.append(best, print, bestUnit)
	} else {
		d.candidates[key] = d.insert(list, print)
	}
	d.mu.Unlock()

	if detected != nil && d.onDetected != nil {
		d.onDetected(*detected)
	}
	if updated != nil && d.onUpdated != nil {
		d.onUpdated(*updated)
	}
}

func (d *GapDetector) insert(list []*gapCandidate, print Print) []*gapCandidate {
	if len(list) >= d.cfg.MaxCandidatesPerKey {
		drop := -1
		for i, c := range list {
			if c.confirmed {
				continue
			}
			if drop < 0 || c.prints[len(c.prints)-1].Timestamp.Before(list[drop].prints[len(list[drop].prints)-1].Timestamp) {
				drop = i
			}
		}
		if drop < 0 {
			return list
		}
		list = append(list[:drop], list[drop+1:]...)
	}

	d.seq++
	return append(list, &gapCandidate{
		id:            fmt.Sprintf("%s-%s-g-%d-%d", print.Symbol, print.Side, print.Timestamp.UnixNano(), d.seq),
		symbol:        print.Symbol,
		side:          print.Side,
		prints:        []SeriesPrint{{Notional: print.Notional, Qty: print.Qty, Price: print.Price, Timestamp: print.Timestamp}},
		stored:        1,
		firstPrice:    print.Price,
		totalNotional: print.Notional,
	})
}

func (d *GapDetector) score(c *gapCandidate, print Print) (float64, float64, bool) {
	median := d.medianNotional(c.prints)
	if median <= 0 {
		return 0, 0, false
	}
	if math.Abs(print.Notional-median)/median > d.cfg.VolumeTolerance {
		return 0, 0, false
	}

	gap := print.Timestamp.Sub(c.prints[len(c.prints)-1].Timestamp).Seconds()
	if gap < d.cfg.MinUnitSec || gap > d.cfg.MaxGapSec {
		return 0, 0, false
	}

	if c.confirmed {
		ticks := math.Round(gap / c.unit)
		if ticks < 1 {
			return 0, 0, false
		}
		residual := math.Abs(gap-ticks*c.unit) / c.unit
		if residual > d.cfg.MaxResidual {
			return 0, 0, false
		}
		return c.unit, residual, true
	}

	gaps := d.window(c.gaps, gap)
	unit, residual, ok := d.fit(gaps)
	if !ok {
		return 0, 0, false
	}
	return unit, residual, true
}

func (d *GapDetector) fit(gaps []float64) (float64, float64, bool) {
	smallest := math.MaxFloat64
	for _, g := range gaps {
		smallest = math.Min(smallest, g)
	}

	for k := 1; k <= d.cfg.MaxGapTicks; k++ {
		guess := smallest / float64(k)
		if guess < d.cfg.MinUnitSec {
			break
		}
		unit, residual, ok := d.fitUnit(gaps, guess)
		if ok {
			return unit, residual, true
		}
	}
	return 0, 0, false
}

func (d *GapDetector) fitUnit(gaps []float64, guess float64) (float64, float64, bool) {
	sum, ticks := 0.0, 0.0
	for _, g := range gaps {
		n := math.Round(g / guess)
		if n < 1 || n > float64(d.cfg.MaxGapTicks) {
			return 0, 0, false
		}
		sum += g
		ticks += n
	}
	unit := sum / ticks
	if unit < d.cfg.MinUnitSec || unit > d.cfg.MaxUnitSec {
		return 0, 0, false
	}

	worst := 0.0
	for _, g := range gaps {
		n := math.Round(g / unit)
		if n < 1 || n > float64(d.cfg.MaxGapTicks) {
			return 0, 0, false
		}
		worst = math.Max(worst, math.Abs(g-n*unit)/unit)
	}
	if worst > d.cfg.MaxResidual {
		return 0, 0, false
	}
	return unit, worst, true
}

func (d *GapDetector) append(c *gapCandidate, print Print, unit float64) (*Series, *Series) {
	last := &c.prints[len(c.prints)-1]
	if last.Price > 0 {
		last.MovePct = (print.Price - last.Price) / last.Price * 100
	}

	gap := print.Timestamp.Sub(last.Timestamp).Seconds()
	c.gaps = append(c.gaps, gap)
	if len(c.gaps) > d.cfg.StatsWindow {
		c.gaps = c.gaps[len(c.gaps)-d.cfg.StatsWindow:]
	}
	c.unit = unit

	c.prints = append(c.prints, SeriesPrint{Notional: print.Notional, Qty: print.Qty, Price: print.Price, Timestamp: print.Timestamp})
	c.stored++
	c.totalNotional += print.Notional
	if len(c.prints) > d.cfg.MaxPrintsStored {
		c.prints = c.prints[len(c.prints)-d.cfg.MaxPrintsStored:]
	}

	if c.confirmed {
		snapshot := d.snapshot(c, true)
		return nil, &snapshot
	}

	if c.stored < d.cfg.MinPrints {
		return nil, nil
	}
	steps, skips := d.shares(c)
	if steps < d.cfg.MinStepShare || skips < d.cfg.MinSkipShare {
		return nil, nil
	}

	c.confirmed = true
	c.detectedAt = print.Timestamp
	snapshot := d.snapshot(c, true)
	return &snapshot, nil
}

func (d *GapDetector) shares(c *gapCandidate) (float64, float64) {
	if len(c.gaps) == 0 {
		return 0, 0
	}
	steps, skips := 0, 0
	for _, g := range c.gaps {
		if math.Round(g/c.unit) >= 2 {
			skips++
		} else {
			steps++
		}
	}
	total := float64(len(c.gaps))
	return float64(steps) / total, float64(skips) / total
}

func (d *GapDetector) snapshot(c *gapCandidate, active bool) Series {
	last := c.prints[len(c.prints)-1]
	move := 0.0
	if c.firstPrice > 0 {
		move = (last.Price - c.firstPrice) / c.firstPrice * 100
	}

	prints := make([]SeriesPrint, len(c.prints))
	copy(prints, c.prints)

	return Series{
		ID:            c.id,
		Symbol:        c.symbol,
		Side:          c.side,
		IntervalSec:   c.unit,
		AvgNotional:   d.medianNotional(c.prints),
		TotalNotional: c.totalNotional,
		PrintsCount:   c.stored,
		Prints:        prints,
		LastPrint:     last,
		FirstPrice:    c.firstPrice,
		LastPrice:     last.Price,
		MovePct:       move,
		StartedAt:     c.prints[0].Timestamp,
		DetectedAt:    c.detectedAt,
		LastPrintAt:   last.Timestamp,
		Active:        active,
	}
}

func (d *GapDetector) Sweep(now time.Time) {
	d.mu.Lock()
	var finished []Series
	for key, list := range d.candidates {
		kept := list[:0]
		for _, c := range list {
			idle := now.Sub(c.prints[len(c.prints)-1].Timestamp).Seconds()
			if idle <= d.cfg.MaxGapSec {
				kept = append(kept, c)
				continue
			}
			if c.confirmed {
				finished = append(finished, d.snapshot(c, false))
			}
		}
		if len(kept) == 0 {
			delete(d.candidates, key)
			continue
		}
		d.candidates[key] = kept
	}
	d.mu.Unlock()

	if d.onFinished == nil {
		return
	}
	for _, series := range finished {
		d.onFinished(series)
	}
}

func (d *GapDetector) window(gaps []float64, extra float64) []float64 {
	tail := gaps
	if len(tail) >= d.cfg.StatsWindow {
		tail = tail[len(tail)-d.cfg.StatsWindow+1:]
	}
	out := make([]float64, 0, len(tail)+1)
	out = append(out, tail...)
	return append(out, extra)
}

func (d *GapDetector) medianNotional(prints []SeriesPrint) float64 {
	tail := prints
	if len(tail) > d.cfg.StatsWindow {
		tail = tail[len(tail)-d.cfg.StatsWindow:]
	}
	d.buf = d.buf[:0]
	for _, p := range tail {
		d.buf = append(d.buf, p.Notional)
	}
	return median(d.buf)
}
