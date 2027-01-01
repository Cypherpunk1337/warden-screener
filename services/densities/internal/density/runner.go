package density

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
	"warden/services/densities/internal/database"
	"warden/services/densities/internal/orderbook"
	symbolsync "warden/services/densities/internal/sync"
)

type Runner struct {
	ctx         context.Context
	detector    *Detector
	obmView     orderbook.BookViewProvider
	densityRepo *database.DensityRepo
	nc          *nats.Conn
	exchange    string
	marketType  string
	changes     <-chan symbolsync.SymbolChange

	mu                sync.RWMutex
	baseAssets        map[string]string
	lastDistanceCheck map[string]float64
	lastDistances     map[string]float64
	approaching       map[string]bool
	lastBaselineAt    map[string]float64
	lastClusterAt     map[string]float64
	clusterInterval   float64

	baselineRangePercent   float64
	baselineDustFraction   float64
	baselineIntervalSecond float64

	enterPercent float64
	rearmPercent float64

	distanceUpdateStep float64

	dbMu             sync.Mutex
	dbPending        map[string]dbOp
	dbClusterPending map[string]clusterOp
}

type dbOp struct {
	remove bool
	row    database.DensityRow
}

type clusterOp struct {
	remove bool
	row    database.ClusterRow
}

func NewRunner(
	ctx context.Context,
	detector *Detector,
	obm orderbook.BookViewProvider,
	densityRepo *database.DensityRepo,
	nc *nats.Conn,
	exchange, marketType string,
	changes <-chan symbolsync.SymbolChange,
) *Runner {
	r := &Runner{
		ctx:               ctx,
		detector:          detector,
		densityRepo:       densityRepo,
		nc:                nc,
		exchange:          exchange,
		marketType:        marketType,
		changes:           changes,
		baseAssets:        make(map[string]string),
		lastDistanceCheck: make(map[string]float64),
		lastDistances:     make(map[string]float64),
		approaching:       make(map[string]bool),
		lastBaselineAt:    make(map[string]float64),
		lastClusterAt:     make(map[string]float64),
		dbPending:         make(map[string]dbOp),
		dbClusterPending:  make(map[string]clusterOp),
	}
	r.setOrderbookManager(obm)
	return r
}

func (r *Runner) SetOrderbookManager(obm orderbook.BookViewProvider) {
	r.setOrderbookManager(obm)
}

func (r *Runner) SetApproachThresholds(enterPercent, rearmPercent float64) {
	r.enterPercent = enterPercent
	r.rearmPercent = rearmPercent
	if enterPercent > 0 && rearmPercent <= enterPercent {
		slog.Warn("density: approach disabled, rearm percent must exceed enter percent",
			"enter_percent", enterPercent, "rearm_percent", rearmPercent)
	}
}

func (r *Runner) SetBaselineParams(rangePercent, dustFraction, intervalSeconds float64) {
	r.baselineRangePercent = rangePercent
	r.baselineDustFraction = dustFraction
	r.baselineIntervalSecond = intervalSeconds
}

func (r *Runner) SetDistanceUpdateStep(percent float64) {
	r.distanceUpdateStep = percent
}

func (r *Runner) SetClusterInterval(seconds float64) {
	r.clusterInterval = seconds
}

func (r *Runner) clusterDue(symbol string, now float64) bool {
	if r.clusterInterval <= 0 {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if last, ok := r.lastClusterAt[symbol]; ok && now-last < r.clusterInterval {
		return false
	}
	r.lastClusterAt[symbol] = now
	return true
}

func (r *Runner) baselineDue(symbol string, now float64, force bool) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	last, ok := r.lastBaselineAt[symbol]
	if !force && ok && now-last < r.baselineIntervalSecond {
		return false
	}
	r.lastBaselineAt[symbol] = now
	return true
}

func (r *Runner) SetBaseAsset(symbol, baseAsset string) {
	r.mu.Lock()
	r.baseAssets[symbol] = baseAsset
	r.mu.Unlock()
}

func (r *Runner) OnBookDelta(delta orderbook.BookDelta) {
	r.mu.RLock()
	baseAsset := r.baseAssets[delta.Symbol]
	r.mu.RUnlock()

	if r.obmView == nil {
		return
	}

	var (
		midPrice float64
		events   []DensityEvent
	)
	now := float64(delta.ExchangeTimeMs) / 1000.0
	if r.obmView.WithBook(delta.Symbol, func(view orderbook.BookView) {
		midPrice = midPriceFromBookView(view)
		refresh := r.baselineDue(delta.Symbol, now, !r.detector.HasBaseline(delta.Symbol))
		if refresh {
			if avg, ok := ComputeAvgLevel(view, r.baselineRangePercent, r.baselineDustFraction); ok {
				r.detector.SetBaseline(delta.Symbol, avg)
			}
		}
		if refresh || delta.Bootstrap {
			events = r.detector.ScanBook(delta.Symbol, view, baseAsset, delta.ExchangeTimeMs)
		} else {
			events = r.detector.ApplyDiff(delta.Symbol, delta, baseAsset, delta.ExchangeTimeMs, midPrice)
		}
		if r.clusterDue(delta.Symbol, now) {
			events = append(events, r.detector.ScanClusters(delta.Symbol, view, baseAsset, delta.ExchangeTimeMs)...)
		}
	}) {
		r.processDepthScan(delta.Symbol, baseAsset, delta.ExchangeTimeMs, midPrice, delta.Bootstrap, events)
		return
	}
}

func (r *Runner) processDepthScan(symbol, baseAsset string, exchangeTimeMs int64, midPrice float64, bootstrap bool, events []DensityEvent) {
	for _, ev := range events {
		ev.Exchange = r.exchange
		ev.MarketType = r.marketType
		ev.BaseAsset = baseAsset
		ev.MidPrice = midPrice
		if midPrice > 0 {
			ev.DistancePercent = (ev.Price - midPrice) / midPrice * 100
		}

		if ev.Kind != KindCluster {
			key := densityKey(ev.Symbol, ev.Side, ev.Price)
			r.mu.Lock()
			if ev.EventType == EventDisappeared {
				delete(r.lastDistances, key)
				delete(r.approaching, key)
			} else {
				r.lastDistances[key] = ev.DistancePercent
			}
			r.mu.Unlock()
		}

		r.handleEvent(ev)
	}

	now := float64(exchangeTimeMs) / 1000.0

	if midPrice > 0 {
		for _, ev := range r.checkApproach(symbol, midPrice, bootstrap) {
			r.handleEvent(ev)
		}
	}

	r.mu.RLock()
	lastCheck := r.lastDistanceCheck[symbol]
	r.mu.RUnlock()

	if midPrice > 0 && now-lastCheck >= 3.0 {
		r.emitDistanceUpdates(symbol, midPrice, now)
	}
}

func (r *Runner) setOrderbookManager(obm orderbook.BookViewProvider) {
	r.obmView = obm
}

func midPriceFromBookView(view orderbook.BookView) float64 {
	if view.HasBestBid && view.HasBestAsk {
		return (view.BestBid.Price + view.BestAsk.Price) / 2
	}
	return 0
}

func (r *Runner) emitDistanceUpdates(symbol string, midPrice, now float64) {
	confirmed := r.detector.GetConfirmedForSymbol(symbol)

	var events []DensityEvent

	r.mu.Lock()
	r.lastDistanceCheck[symbol] = now
	baseAsset := r.baseAssets[symbol]
	for _, td := range confirmed {
		key := densityKey(td.Symbol, td.Side, td.Price)
		newDistance := (td.Price - midPrice) / midPrice * 100
		if prev, exists := r.lastDistances[key]; exists && math.Abs(prev-newDistance) < r.distanceUpdateStep {
			continue
		}
		r.lastDistances[key] = newDistance
		ev := eventFromTracked(&td)
		ev.Exchange = r.exchange
		ev.MarketType = r.marketType
		ev.BaseAsset = baseAsset
		ev.EventType = Updated
		ev.MidPrice = midPrice
		ev.DistancePercent = newDistance
		events = append(events, ev)
	}
	r.mu.Unlock()

	for _, ev := range events {
		r.handleEvent(ev)
	}
}

func (r *Runner) checkApproach(symbol string, midPrice float64, bootstrap bool) []DensityEvent {
	if r.enterPercent <= 0 || r.rearmPercent <= r.enterPercent {
		return nil
	}

	var events []DensityEvent

	r.mu.Lock()
	baseAsset := r.baseAssets[symbol]
	r.detector.ForEachConfirmedForSymbol(symbol, func(td *TrackedDensity) {
		key := densityKey(td.Symbol, td.Side, td.Price)
		distance := (td.Price - midPrice) / midPrice * 100
		abs := distance
		if abs < 0 {
			abs = -abs
		}
		if r.approaching[key] {
			if abs > r.rearmPercent {
				delete(r.approaching, key)
			}
			return
		}
		if abs >= r.enterPercent {
			return
		}
		r.approaching[key] = true
		if bootstrap {
			return
		}
		ev := eventFromTracked(td)
		ev.Exchange = r.exchange
		ev.MarketType = r.marketType
		ev.BaseAsset = baseAsset
		ev.EventType = Approach
		ev.MidPrice = midPrice
		ev.DistancePercent = distance
		events = append(events, ev)
	})
	r.detector.ForEachConfirmedCluster(symbol, func(c *TrackedCluster) {
		key := "cluster:" + c.ID
		edge := c.nearestPrice()
		distance := (edge - midPrice) / midPrice * 100
		abs := distance
		if abs < 0 {
			abs = -abs
		}
		if r.approaching[key] {
			if abs > r.rearmPercent {
				delete(r.approaching, key)
			}
			return
		}
		if abs >= r.enterPercent {
			return
		}
		r.approaching[key] = true
		if bootstrap {
			return
		}
		ev := clusterEvent(c, Approach)
		ev.Exchange = r.exchange
		ev.MarketType = r.marketType
		ev.BaseAsset = baseAsset
		ev.MidPrice = midPrice
		ev.DistancePercent = distance
		events = append(events, ev)
	})
	r.mu.Unlock()

	return events
}

func (r *Runner) OnTrade(symbol string, takerIsBuy bool, price, notionalUSDT float64, exchangeTimeMs int64) {
	wallSide := Bid
	if takerIsBuy {
		wallSide = Ask
	}

	now := float64(exchangeTimeMs) / 1000.0
	ev := r.detector.RecordTrade(symbol, wallSide, price, notionalUSDT, now)
	if ev == nil {
		return
	}

	ev.Exchange = r.exchange
	ev.MarketType = r.marketType
	r.mu.RLock()
	ev.BaseAsset = r.baseAssets[symbol]
	if dist, ok := r.lastDistances[densityKey(symbol, wallSide, price)]; ok {
		ev.DistancePercent = dist
	}
	r.mu.RUnlock()

	r.handleEvent(*ev)
}

func (r *Runner) HandleChanges(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case change, ok := <-r.changes:
			if !ok {
				return
			}
			if change.Active {
				r.mu.Lock()
				r.baseAssets[change.Symbol] = change.BaseAsset
				r.mu.Unlock()
			} else {
				r.mu.RLock()
				baseAsset := r.baseAssets[change.Symbol]
				r.mu.RUnlock()

				events := r.detector.RemoveSymbol(change.Symbol)
				for _, ev := range events {
					ev.Exchange = r.exchange
					ev.MarketType = r.marketType
					ev.BaseAsset = baseAsset

					key := densityKey(ev.Symbol, ev.Side, ev.Price)
					r.mu.Lock()
					delete(r.lastDistances, key)
					delete(r.approaching, key)
					r.mu.Unlock()

					r.handleEvent(ev)
				}
				r.mu.Lock()
				delete(r.baseAssets, change.Symbol)
				delete(r.lastDistanceCheck, change.Symbol)
				delete(r.lastBaselineAt, change.Symbol)
				delete(r.lastClusterAt, change.Symbol)
				r.mu.Unlock()
			}
		}
	}
}

func (r *Runner) handleEvent(ev DensityEvent) {
	if ev.Kind == KindCluster {
		if ev.EventType == EventDisappeared {
			r.mu.Lock()
			delete(r.approaching, "cluster:"+ev.ClusterID)
			r.mu.Unlock()
		}
		if ev.EventType != Approach {
			r.queueCluster(ev)
		}
		r.publish(ev)
		return
	}
	switch ev.EventType {
	case Appeared, Updated:
		crossed1x := floatToTime(ev.Crossed1xAt)
		r.queueDB(densityKey(ev.Symbol, ev.Side, ev.Price), dbOp{row: database.DensityRow{
			Exchange:        ev.Exchange,
			MarketType:      ev.MarketType,
			Symbol:          ev.Symbol,
			Side:            string(ev.Side),
			Price:           ev.Price,
			VolumeUSDT:      ev.VolumeUSDT,
			State:           string(Confirmed),
			BaseAsset:       ev.BaseAsset,
			BaseSize:        ev.BaseSize,
			SizeClass:       string(ev.SizeClass),
			AvgLevelUSDT:    ev.AvgLevelUSDT,
			Crossed1xAt:     crossed1x,
			Crossed2xAt:     floatToTimePtr(ev.Crossed2xAt),
			Crossed3xAt:     floatToTimePtr(ev.Crossed3xAt),
			Crossed4xAt:     floatToTimePtr(ev.Crossed4xAt),
			Crossed5xAt:     floatToTimePtr(ev.Crossed5xAt),
			Crossed6xAt:     floatToTimePtr(ev.Crossed6xAt),
			Crossed7xAt:     floatToTimePtr(ev.Crossed7xAt),
			Crossed8xAt:     floatToTimePtr(ev.Crossed8xAt),
			Crossed9xAt:     floatToTimePtr(ev.Crossed9xAt),
			Crossed10xAt:    floatToTimePtr(ev.Crossed10xAt),
			LastSeenAt:      time.Now(),
			MidPrice:        ev.MidPrice,
			DistancePercent: ev.DistancePercent,
		}})
	case EventDisappeared:
		r.queueDB(densityKey(ev.Symbol, ev.Side, ev.Price), dbOp{remove: true, row: database.DensityRow{
			Symbol: ev.Symbol,
			Side:   string(ev.Side),
			Price:  ev.Price,
		}})
	}

	r.publish(ev)
}

func (r *Runner) publish(ev DensityEvent) {
	data, err := json.Marshal(ev)
	if err != nil {
		slog.Error("density: marshal event failed", "error", err)
		return
	}

	subject := fmt.Sprintf("density.%s.%s.%s", ev.EventType, r.exchange, r.marketType)
	if err := r.nc.Publish(subject, data); err != nil {
		slog.Error("density: publish failed", "subject", subject, "error", err)
		return
	}

	slog.Debug("density event",
		"type", ev.EventType,
		"symbol", ev.Symbol,
		"side", ev.Side,
		"price", ev.Price,
		"volume_usdt", ev.VolumeUSDT,
		"size_class", ev.SizeClass,
		"ratio", ev.Ratio,
	)
}

func floatToTime(v float64) time.Time {
	return time.Unix(int64(v), int64((v-float64(int64(v)))*1e9))
}

func floatToTimePtr(v float64) *time.Time {
	if v == 0 {
		return nil
	}
	t := floatToTime(v)
	return &t
}

func (r *Runner) queueCluster(ev DensityEvent) {
	op := clusterOp{remove: ev.EventType == EventDisappeared, row: database.ClusterRow{
		ClusterID:       ev.ClusterID,
		Symbol:          ev.Symbol,
		BaseAsset:       ev.BaseAsset,
		Side:            string(ev.Side),
		Price:           ev.Price,
		PriceFrom:       ev.PriceFrom,
		PriceTo:         ev.PriceTo,
		VolumeUSDT:      ev.VolumeUSDT,
		AvgLevelUSDT:    ev.AvgLevelUSDT,
		SizeClass:       string(ev.SizeClass),
		Levels:          toDBLevels(ev.Levels),
		FirstSeenAt:     floatToTime(ev.Crossed1xAt),
		LastSeenAt:      time.Now(),
		MidPrice:        ev.MidPrice,
		DistancePercent: ev.DistancePercent,
	}}
	r.dbMu.Lock()
	r.dbClusterPending[ev.ClusterID] = op
	r.dbMu.Unlock()
}

func toDBLevels(levels []ClusterLevel) []database.ClusterLevelRow {
	out := make([]database.ClusterLevelRow, len(levels))
	for i, l := range levels {
		out[i] = database.ClusterLevelRow{Price: l.Price, VolumeUSDT: l.VolumeUSDT}
	}
	return out
}

func (r *Runner) queueDB(key string, op dbOp) {
	r.dbMu.Lock()
	r.dbPending[key] = op
	r.dbMu.Unlock()
}

func (r *Runner) StartDBWriter(interval time.Duration) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-r.ctx.Done():
				flushCtx, cancel := context.WithTimeout(context.Background(), interval)
				r.flushDB(flushCtx)
				cancel()
				return
			case <-ticker.C:
				r.flushDB(r.ctx)
			}
		}
	}()
}

func (r *Runner) flushClusters(ctx context.Context) {
	r.dbMu.Lock()
	if len(r.dbClusterPending) == 0 {
		r.dbMu.Unlock()
		return
	}
	taken := r.dbClusterPending
	r.dbClusterPending = make(map[string]clusterOp, len(taken))
	r.dbMu.Unlock()

	var upserts []database.ClusterRow
	var deletes []string
	for id, op := range taken {
		if op.remove {
			deletes = append(deletes, id)
			continue
		}
		upserts = append(upserts, op.row)
	}
	if err := r.densityRepo.ApplyClusterBatch(ctx, r.exchange, r.marketType, upserts, deletes); err != nil {
		slog.Error("density: cluster batch failed", "upserts", len(upserts), "deletes", len(deletes), "error", err)
		r.dbMu.Lock()
		for id, op := range taken {
			if _, newer := r.dbClusterPending[id]; !newer {
				r.dbClusterPending[id] = op
			}
		}
		r.dbMu.Unlock()
	}
}

func (r *Runner) flushDB(ctx context.Context) {
	r.flushClusters(ctx)
	r.dbMu.Lock()
	if len(r.dbPending) == 0 {
		r.dbMu.Unlock()
		return
	}
	taken := r.dbPending
	r.dbPending = make(map[string]dbOp, len(taken))
	r.dbMu.Unlock()

	upserts := make([]database.DensityRow, 0, len(taken))
	var deleteSymbols, deleteSides []string
	var deletePrices []float64
	for _, op := range taken {
		if op.remove {
			deleteSymbols = append(deleteSymbols, op.row.Symbol)
			deleteSides = append(deleteSides, op.row.Side)
			deletePrices = append(deletePrices, op.row.Price)
			continue
		}
		upserts = append(upserts, op.row)
	}

	if err := r.densityRepo.ApplyBatch(ctx, r.exchange, r.marketType, upserts, deleteSymbols, deleteSides, deletePrices); err != nil {
		slog.Error("density: db batch failed", "upserts", len(upserts), "deletes", len(deleteSymbols), "error", err)
		r.dbMu.Lock()
		for key, op := range taken {
			if _, newer := r.dbPending[key]; !newer {
				r.dbPending[key] = op
			}
		}
		r.dbMu.Unlock()
	}
}
