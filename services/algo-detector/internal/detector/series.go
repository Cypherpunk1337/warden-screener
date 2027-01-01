package detector

import (
	"fmt"
	"math"
	"sort"
	"sync"
	"time"
)

type SeriesPrint struct {
	Notional  float64   `json:"notional"`
	Qty       float64   `json:"qty"`
	Price     float64   `json:"price"`
	MovePct   float64   `json:"move_pct"`
	Timestamp time.Time `json:"timestamp"`
}

type Series struct {
	ID            string
	Symbol        string
	Side          string
	IntervalSec   float64
	AvgNotional   float64
	TotalNotional float64
	PrintsCount   int
	Prints        []SeriesPrint
	LastPrint     SeriesPrint
	FirstPrice    float64
	LastPrice     float64
	MovePct       float64
	StartedAt     time.Time
	DetectedAt    time.Time
	LastPrintAt   time.Time
	Active        bool
}

type SeriesConfig struct {
	VolumeTolerance      float64
	MaxCV                float64
	MinPrints            int
	MinIntervalSec       float64
	MaxIntervalSec       float64
	MinPrintNotional     float64
	FinishFactor         float64
	MaxSkippedTicks      int
	StatsWindow          int
	MaxPrintsStored      int
	MaxCandidatesPerKey  int
	MaxIntervalDeviation float64
}

type candidate struct {
	id            string
	symbol        string
	side          string
	prints        []SeriesPrint
	stored        int
	intervals     []float64
	confirmed     bool
	detectedAt    time.Time
	firstPrice    float64
	totalNotional float64
}

type SeriesDetector struct {
	mu         sync.Mutex
	cfg        SeriesConfig
	seq        uint64
	buf        []float64
	candidates map[string][]*candidate
	onDetected func(Series)
	onUpdated  func(Series)
	onFinished func(Series)
}

func NewSeriesDetector(cfg SeriesConfig, onDetected, onUpdated, onFinished func(Series)) *SeriesDetector {
	return &SeriesDetector{
		cfg:        cfg,
		candidates: make(map[string][]*candidate),
		onDetected: onDetected,
		onUpdated:  onUpdated,
		onFinished: onFinished,
	}
}

func (d *SeriesDetector) Add(print Print) {
	if print.Notional < d.cfg.MinPrintNotional {
		return
	}

	key := print.Symbol + "|" + print.Side

	d.mu.Lock()
	list := d.candidates[key]

	best := -1
	bestScore := math.MaxFloat64
	bestConfirmed := false
	for i, c := range list {
		if bestConfirmed && !c.confirmed {
			continue
		}
		score, ok := d.score(c, print)
		if !ok {
			continue
		}
		if c.confirmed != bestConfirmed || score < bestScore {
			best = i
			bestScore = score
			bestConfirmed = c.confirmed
		}
	}

	var detected, updated *Series
	if best >= 0 {
		detected, updated = d.append(list[best], print)
	} else {
		list = d.insert(list, print)
		d.candidates[key] = list
	}
	d.mu.Unlock()

	if detected != nil && d.onDetected != nil {
		d.onDetected(*detected)
	}
	if updated != nil && d.onUpdated != nil {
		d.onUpdated(*updated)
	}
}

func (d *SeriesDetector) insert(list []*candidate, print Print) []*candidate {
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
	return append(list, &candidate{
		id:            fmt.Sprintf("%s-%s-%d-%d", print.Symbol, print.Side, print.Timestamp.UnixNano(), d.seq),
		symbol:        print.Symbol,
		side:          print.Side,
		prints:        []SeriesPrint{{Notional: print.Notional, Qty: print.Qty, Price: print.Price, Timestamp: print.Timestamp}},
		stored:        1,
		firstPrice:    print.Price,
		totalNotional: print.Notional,
	})
}

func (d *SeriesDetector) tick(c *candidate, print Print) (float64, bool) {
	last := c.prints[len(c.prints)-1]
	interval := print.Timestamp.Sub(last.Timestamp).Seconds()

	if len(c.intervals) == 0 {
		if interval < d.cfg.MinIntervalSec || interval > d.cfg.MaxIntervalSec {
			return 0, false
		}
		return interval, true
	}

	median := d.medianFloat(c.intervals)
	if median <= 0 {
		return 0, false
	}

	ticks := int(math.Round(interval / median))
	if ticks < 1 {
		ticks = 1
	}
	maxTicks := 1
	if c.confirmed {
		maxTicks = d.cfg.MaxSkippedTicks + 1
	}
	if ticks > maxTicks {
		return 0, false
	}

	base := interval / float64(ticks)
	if base < d.cfg.MinIntervalSec || base > d.cfg.MaxIntervalSec {
		return 0, false
	}
	if math.Abs(base-median)/median > d.cfg.MaxIntervalDeviation {
		return 0, false
	}
	return base, true
}

func (d *SeriesDetector) score(c *candidate, print Print) (float64, bool) {
	median := d.medianNotional(c.prints)
	if median <= 0 {
		return 0, false
	}
	volDiff := math.Abs(print.Notional-median) / median
	if volDiff > d.cfg.VolumeTolerance {
		return 0, false
	}

	base, ok := d.tick(c, print)
	if !ok {
		return 0, false
	}

	if len(c.intervals) == 0 {
		return volDiff, true
	}

	cv := d.cvWith(c.intervals, base)
	if cv > d.cfg.MaxCV {
		return 0, false
	}
	return cv, true
}

func (d *SeriesDetector) append(c *candidate, print Print) (*Series, *Series) {
	last := &c.prints[len(c.prints)-1]
	if last.Price > 0 {
		last.MovePct = (print.Price - last.Price) / last.Price * 100
	}

	base, ok := d.tick(c, print)
	if !ok {
		return nil, nil
	}
	c.intervals = append(c.intervals, base)
	if len(c.intervals) > d.cfg.StatsWindow {
		c.intervals = c.intervals[len(c.intervals)-d.cfg.StatsWindow:]
	}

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
	if coefficientOfVariation(c.intervals) > d.cfg.MaxCV {
		return nil, nil
	}

	c.confirmed = true
	c.detectedAt = print.Timestamp
	snapshot := d.snapshot(c, true)
	return &snapshot, nil
}

func (d *SeriesDetector) snapshot(c *candidate, active bool) Series {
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
		IntervalSec:   d.medianFloat(c.intervals),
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

func (d *SeriesDetector) Sweep(now time.Time) {
	d.mu.Lock()
	var finished []Series
	for key, list := range d.candidates {
		kept := list[:0]
		for _, c := range list {
			last := c.prints[len(c.prints)-1]
			idle := now.Sub(last.Timestamp).Seconds()

			if !c.confirmed {
				if idle > d.cfg.MaxIntervalSec {
					continue
				}
				kept = append(kept, c)
				continue
			}

			deadline := d.medianFloat(c.intervals) * (float64(d.cfg.MaxSkippedTicks) + d.cfg.FinishFactor)
			if idle <= deadline {
				kept = append(kept, c)
				continue
			}
			finished = append(finished, d.snapshot(c, false))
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

func (d *SeriesDetector) medianNotional(prints []SeriesPrint) float64 {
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

func (d *SeriesDetector) medianFloat(values []float64) float64 {
	tail := values
	if len(tail) > d.cfg.StatsWindow {
		tail = tail[len(tail)-d.cfg.StatsWindow:]
	}
	d.buf = d.buf[:0]
	d.buf = append(d.buf, tail...)
	return median(d.buf)
}

func (d *SeriesDetector) cvWith(values []float64, extra float64) float64 {
	tail := values
	if len(tail) >= d.cfg.StatsWindow {
		tail = tail[len(tail)-d.cfg.StatsWindow+1:]
	}
	d.buf = d.buf[:0]
	d.buf = append(d.buf, tail...)
	d.buf = append(d.buf, extra)
	return coefficientOfVariation(d.buf)
}

func median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sort.Float64s(values)
	mid := len(values) / 2
	if len(values)%2 == 1 {
		return values[mid]
	}
	return (values[mid-1] + values[mid]) / 2
}

func coefficientOfVariation(values []float64) float64 {
	if len(values) < 2 {
		return 0
	}
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	mean := sum / float64(len(values))
	if mean <= 0 {
		return math.MaxFloat64
	}
	variance := 0.0
	for _, v := range values {
		diff := v - mean
		variance += diff * diff
	}
	return math.Sqrt(variance/float64(len(values))) / mean
}
