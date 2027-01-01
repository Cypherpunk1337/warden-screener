package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"warden/internal/liveproxy"
	"warden/services/hyperliquid-twap/internal/asset"
	"warden/services/hyperliquid-twap/internal/config"
	"warden/services/hyperliquid-twap/internal/database"
	"warden/services/hyperliquid-twap/internal/detector"
	"warden/services/hyperliquid-twap/internal/hl"
	"warden/services/hyperliquid-twap/internal/hypurrscan"
	"warden/services/hyperliquid-twap/internal/publisher"
	"warden/services/hyperliquid-twap/internal/state"
)

const (
	finalizeGraceSec = 60
	staleFinalizeMin = 5
	exchange         = "hyperliquid"
)

type runtime struct {
	cfg       config.Config
	pool      *pgxpool.Pool
	repo      *database.Repo
	nc        *nats.Conn
	hypClient *hypurrscan.Client
	hlClient  *hl.Client
	wsPool    *hl.WSPool
	pub       *publisher.Publisher
	store     *state.Store
	assetMaps atomic.Pointer[asset.Maps]
	mids      atomic.Pointer[map[string]float64]
}

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))

	cfg, err := config.FromEnv()
	if err != nil {
		slog.Error("config load failed", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("postgres connect failed", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	nc, err := nats.Connect(cfg.NatsURL)
	if err != nil {
		slog.Error("nats connect failed", "error", err)
		os.Exit(1)
	}
	defer nc.Close()

	httpClient := &http.Client{Timeout: time.Duration(cfg.HTTPRequestTimeoutSec) * time.Second}
	hlProxies := parseProxyList(liveproxy.Filter(ctx, cfg.HLProxies, cfg.HLInfoURL, time.Duration(cfg.HTTPRequestTimeoutSec)*time.Second))
	hlTimeout := time.Duration(cfg.HTTPRequestTimeoutSec) * time.Second
	hlCooldown := time.Duration(cfg.HLProxyCooldownSec) * time.Second
	hlClient, err := hl.NewClient(cfg.HLInfoURL, hlTimeout, hlProxies, hlCooldown)
	if err != nil {
		slog.Error("hl client init failed", "error", err)
		os.Exit(1)
	}
	if len(hlProxies) > 0 {
		slog.Info("hl proxy pool initialized", "count", len(hlProxies))
	}
	hypClient := hypurrscan.NewClient(cfg.HypurrscanBaseURL, httpClient)

	rt := &runtime{
		cfg:       cfg,
		pool:      pool,
		repo:      database.NewRepo(pool),
		nc:        nc,
		hypClient: hypClient,
		hlClient:  hlClient,
		pub:       publisher.New(nc, exchange),
		store:     state.New(),
	}

	loader := asset.NewLoader(hlClient)
	maps, err := loader.Load(ctx)
	if err != nil {
		slog.Error("asset map initial load failed", "error", err)
		os.Exit(1)
	}
	rt.assetMaps.Store(maps)
	slog.Info("asset map loaded", "perp", len(maps.Display))

	mids, err := hlClient.FetchAllMids(ctx)
	if err != nil {
		slog.Error("initial allMids fetch failed", "error", err)
		os.Exit(1)
	}
	rt.mids.Store(&mids)

	if err := rt.recoverState(ctx); err != nil {
		slog.Error("recover state failed", "error", err)
		os.Exit(1)
	}

	if err := rt.recoverFinalized(ctx); err != nil {
		slog.Error("recover finalized failed", "error", err)
		os.Exit(1)
	}

	wsBackoff := time.Duration(cfg.HLWsReconnectBackoffMs) * time.Millisecond
	rt.wsPool = hl.NewWSPool(ctx, cfg.HLWsURL, hlProxies, hl.WSHandlers{
		OnTwapStates:  rt.onTwapStates,
		OnSliceFills:  rt.onSliceFills,
		OnTwapHistory: rt.onTwapHistory,
	}, wsBackoff)
	defer rt.wsPool.Close()
	slog.Info("ws pool initialized", "connections", len(hlProxies))

	for _, u := range rt.uniqueActiveUsers() {
		if err := rt.wsPool.Subscribe(u); err != nil {
			slog.Warn("ws subscribe (recovery) failed", "user", u, "err", err)
		}
	}

	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector())
	reg.MustRegister(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))

	var ready atomic.Bool
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/ready", func(w http.ResponseWriter, r *http.Request) {
		if ready.Load() {
			w.WriteHeader(http.StatusOK)
		} else {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	})
	mux.Handle("GET /metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))

	server := &http.Server{
		Addr:         ":8080",
		Handler:      mux,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("http server error", "error", err)
		}
	}()

	ready.Store(true)

	go rt.runHypurrLoop(ctx)
	go rt.runMidsLoop(ctx)
	go rt.runAssetRefreshLoop(ctx, loader)
	go rt.runRetentionLoop(ctx)

	<-ctx.Done()
	slog.Info("shutdown signal received")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = server.Shutdown(shutdownCtx)
}

func (rt *runtime) recoverState(ctx context.Context) error {
	rows, err := rt.repo.LoadActive(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		published := make(map[int]bool, len(row.PublishedMilestones))
		for _, m := range row.PublishedMilestones {
			published[m] = true
		}
		rt.store.UpsertActive(&state.ActiveTWAP{
			TwapID:              row.TwapID,
			Hash:                row.Hash,
			User:                row.UserAddress,
			Coin:                row.Coin,
			MarketType:          row.MarketType,
			Side:                row.Side,
			Sz:                  row.Sz,
			Minutes:             row.Minutes,
			Randomize:           row.Randomize,
			ReduceOnly:          row.ReduceOnly,
			StartedAt:           row.StartedAt,
			ExecutedSz:          row.ExecutedSz,
			ExecutedNtl:         row.ExecutedNtl,
			TotalNtlAtDetect:    row.TotalNtlAtDetect,
			PublishedMilestones: published,
			DetectedAt:          row.DetectedAt,
			LastSeenAt:          row.LastSeenAt,
		})
	}
	slog.Info("state recovered from database", "active", len(rows))
	return nil
}

func (rt *runtime) recoverFinalized(ctx context.Context) error {
	since := time.Now().Add(-24 * time.Hour)
	finalized, err := rt.repo.LoadFinalized(ctx, since)
	if err != nil {
		return err
	}
	for _, f := range finalized {
		rt.store.MarkFinalized(f.Hash, f.TwapID, f.FinalizedAt)
	}
	slog.Info("finalized recovered", "count", len(finalized))
	return nil
}

func (rt *runtime) uniqueActiveUsers() []string {
	seen := make(map[string]struct{})
	for _, a := range rt.store.ActiveSnapshot() {
		seen[a.User] = struct{}{}
	}
	for _, p := range rt.store.PendingSnapshot() {
		seen[p.User] = struct{}{}
	}
	out := make([]string, 0, len(seen))
	for u := range seen {
		out = append(out, u)
	}
	return out
}

func (rt *runtime) runHypurrLoop(ctx context.Context) {
	ticker := time.NewTicker(time.Duration(rt.cfg.HypurrscanIntervalSec) * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			rt.hypurrTick(ctx)
		}
	}
}

func (rt *runtime) runMidsLoop(ctx context.Context) {
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			mids, err := rt.hlClient.FetchAllMids(ctx)
			if err != nil {
				slog.Error("allMids refresh failed", "error", err)
				continue
			}
			rt.mids.Store(&mids)
		}
	}
}

func (rt *runtime) runAssetRefreshLoop(ctx context.Context, loader *asset.Loader) {
	ticker := time.NewTicker(time.Duration(rt.cfg.AssetRefreshSec) * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			maps, err := loader.Load(ctx)
			if err != nil {
				slog.Error("asset map refresh failed", "error", err)
				continue
			}
			rt.assetMaps.Store(maps)
		}
	}
}

func (rt *runtime) runRetentionLoop(ctx context.Context) {
	rt.cleanupRetention(ctx)
	ticker := time.NewTicker(time.Duration(rt.cfg.RetentionCleanupSec) * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			rt.cleanupRetention(ctx)
		}
	}
}

func (rt *runtime) cleanupRetention(ctx context.Context) {
	before := time.Now().Add(-time.Duration(rt.cfg.RetentionDays) * 24 * time.Hour)
	fills, err := rt.deleteInBatches(ctx, before, rt.repo.DeleteSliceFillsBefore)
	if err != nil {
		slog.Error("retention cleanup (slice fills) failed", "error", err)
	}
	orders, err := rt.deleteInBatches(ctx, before, rt.repo.DeleteFinalizedBefore)
	if err != nil {
		slog.Error("retention cleanup (twaps) failed", "error", err)
	}
	if fills > 0 || orders > 0 {
		slog.Info("retention cleanup done", "deleted_slice_fills", fills, "deleted_twaps", orders, "before", before)
	}
}

func (rt *runtime) deleteInBatches(ctx context.Context, before time.Time, del func(context.Context, time.Time, int) (int64, error)) (int64, error) {
	var total int64
	for ctx.Err() == nil {
		n, err := del(ctx, before, rt.cfg.RetentionBatchSize)
		if err != nil {
			return total, err
		}
		total += n
		if n < int64(rt.cfg.RetentionBatchSize) {
			break
		}
	}
	return total, nil
}

func (rt *runtime) hypurrTick(ctx context.Context) {
	twaps, err := rt.hypClient.FetchAll(ctx)
	if err != nil {
		slog.Error("hypurrscan fetch /twap/* failed", "error", err)
		return
	}

	now := time.Now()
	nowMs := now.UnixMilli()
	maps := rt.assetMaps.Load()
	mids := *rt.mids.Load()

	seenHashes := make(map[string]struct{}, len(twaps))

	for i := range twaps {
		tw := twaps[i]
		if !tw.IsLive(nowMs) {
			continue
		}
		if !maps.Has(tw.Action.Twap.A) {
			continue
		}
		matchCoin, ok := maps.MatchName(tw.Action.Twap.A)
		if !ok {
			continue
		}
		sz, err := tw.SizeFloat()
		if err != nil {
			continue
		}
		markPx := mids[matchCoin]
		totalNtl := sz * markPx
		if totalNtl < rt.cfg.MinNotionalUSD {
			continue
		}

		seenHashes[tw.Hash] = struct{}{}

		if rt.store.IsFinalized(tw.Hash) {
			continue
		}

		if existing, ok := rt.store.ActiveByHash(tw.Hash); ok {
			rt.store.MarkLastSeen(existing.TwapID, now)
			continue
		}

		if _, ok := rt.store.GetPending(tw.Hash); ok {
			rt.store.MarkPendingLastSeen(tw.Hash, now)
			continue
		}

		coin := maps.DisplayName(tw.Action.Twap.A)
		p := &state.PendingTWAP{
			Hash:             tw.Hash,
			User:             tw.User,
			AssetID:          tw.Action.Twap.A,
			Coin:             coin,
			MarketType:       "perp",
			Side:             tw.Side(),
			HypurrStartMs:    tw.Time,
			Sz:               sz,
			Minutes:          tw.Action.Twap.M,
			Randomize:        tw.Action.Twap.T,
			ReduceOnly:       tw.Action.Twap.R,
			Block:            tw.Block,
			DetectedAt:       now,
			LastSeenAt:       now,
			TotalNtlAtDetect: totalNtl,
		}
		rt.store.UpsertPending(p)
		rt.publishDetected(p, now)
		if err := rt.wsPool.Subscribe(p.User); err != nil {
			slog.Warn("ws subscribe failed", "user", p.User, "err", err)
		}
	}

	historyCache := make(map[string][]hl.TwapHistoryEntry)
	for _, a := range rt.store.ActiveSnapshot() {
		if _, ok := seenHashes[a.Hash]; ok {
			continue
		}
		if now.Sub(a.LastSeenAt) > finalizeGraceSec*time.Second {
			rt.finalizeFallback(ctx, a, historyCache)
		}
	}
	for _, p := range rt.store.PendingSnapshot() {
		if _, ok := seenHashes[p.Hash]; ok {
			continue
		}
		if now.Sub(p.LastSeenAt) > finalizeGraceSec*time.Second {
			rt.store.RemovePending(p.Hash)
			rt.maybeUnsubscribe(p.User)
		}
	}
}

func (rt *runtime) onTwapStates(payload hl.WsTwapStatesPayload) {
	maps := rt.assetMaps.Load()
	usedTwapID := make(map[int64]bool)
	for _, p := range rt.store.PendingSnapshot() {
		if p.User != payload.User {
			continue
		}
		matchCoin, ok := maps.MatchName(p.AssetID)
		if !ok {
			continue
		}
		bestIdx := -1
		bestDelta := int64(detector.FirstFillWindowMs + 1)
		for i, st := range payload.States {
			twapID := int64(st.Number)
			if usedTwapID[twapID] {
				continue
			}
			if _, exists := rt.store.GetActive(twapID); exists {
				continue
			}
			s := st.State
			if s.Coin != matchCoin || s.Side != p.Side {
				continue
			}
			delta := s.Timestamp - p.HypurrStartMs
			if delta < 0 {
				delta = -delta
			}
			if delta > detector.FirstFillWindowMs {
				continue
			}
			if delta < bestDelta {
				bestDelta = delta
				bestIdx = i
			}
		}
		if bestIdx < 0 {
			continue
		}
		st := payload.States[bestIdx]
		usedTwapID[int64(st.Number)] = true
		rt.promoteToActive(p, int64(st.Number), st.State)
	}
}

func (rt *runtime) promoteToActive(p *state.PendingTWAP, twapID int64, s hl.WsTwapState) {
	if _, exists := rt.store.GetActive(twapID); exists {
		rt.store.RemovePending(p.Hash)
		return
	}
	now := time.Now()
	execSz, _ := strconv.ParseFloat(s.ExecutedSz, 64)
	execNtl, _ := strconv.ParseFloat(s.ExecutedNtl, 64)
	a := &state.ActiveTWAP{
		TwapID:              twapID,
		Hash:                p.Hash,
		User:                p.User,
		AssetID:             p.AssetID,
		Coin:                p.Coin,
		MarketType:          p.MarketType,
		Side:                p.Side,
		Sz:                  p.Sz,
		Minutes:             p.Minutes,
		Randomize:           p.Randomize,
		ReduceOnly:          p.ReduceOnly,
		StartedAt:           time.UnixMilli(p.HypurrStartMs),
		ExecutedSz:          execSz,
		ExecutedNtl:         execNtl,
		TotalNtlAtDetect:    p.TotalNtlAtDetect,
		PublishedMilestones: make(map[int]bool),
		DetectedAt:          p.DetectedAt,
		LastSeenAt:          now,
	}
	rt.store.RemovePending(p.Hash)
	if !rt.store.InsertIfAbsent(a) {
		return
	}
	if err := rt.repo.Upsert(context.Background(), rt.activeToRow(a, "activated", "", nil)); err != nil {
		slog.Error("twap upsert (started) failed", "twap_id", a.TwapID, "error", err)
	}
	ev := rt.buildEvent(a, 0, "", "", 0, 0, 0, now)
	ev.Pnl = rt.fetchUserPnl(a.User, a.Coin)
	rt.pub.Publish(publisher.KindStarted, ev)
	slog.Info("twap.started", "twap_id", a.TwapID, "user", a.User, "coin", a.Coin, "side", a.Side, "sz", a.Sz, "executed_sz", a.ExecutedSz)
}

func (rt *runtime) onSliceFills(payload hl.WsUserTwapSliceFillsPayload) {
	maps := rt.assetMaps.Load()
	for _, sf := range payload.TwapSliceFills {
		px, err := strconv.ParseFloat(sf.Fill.Px, 64)
		if err != nil {
			continue
		}
		sz, err := strconv.ParseFloat(sf.Fill.Sz, 64)
		if err != nil {
			continue
		}

		row := database.SliceFillRow{
			TwapID: sf.TwapID,
			Time:   time.UnixMilli(sf.Fill.Time),
			Px:     px,
			Sz:     sz,
			Side:   sf.Fill.Side,
			Dir:    sf.Fill.Dir,
			Oid:    sf.Fill.Oid,
			Tid:    sf.Fill.Tid,
			Hash:   sf.Fill.Hash,
		}
		inserted, err := rt.repo.InsertSliceFill(context.Background(), row)
		if err != nil {
			slog.Error("slice fill insert failed", "twap_id", sf.TwapID, "error", err)
		}
		if !inserted {
			continue
		}

		a, ok := rt.findActiveByTwapID(sf.TwapID)
		if !ok {
			a = rt.matchPendingFromSlice(payload.User, sf, maps, px, sz)
			if a == nil {
				continue
			}
		}

		rt.applySliceProgress(a, sz, px, sf.Fill.Time)
	}
}

func (rt *runtime) findActiveByTwapID(twapID int64) (*state.ActiveTWAP, bool) {
	return rt.store.GetActive(twapID)
}

func (rt *runtime) matchPendingFromSlice(user string, sf hl.WsTwapSliceFill, maps *asset.Maps, px, sz float64) *state.ActiveTWAP {
	if a, exists := rt.store.GetActive(sf.TwapID); exists {
		return a
	}
	for _, p := range rt.store.PendingSnapshot() {
		if p.User != user {
			continue
		}
		matchCoin, ok := maps.MatchName(p.AssetID)
		if !ok {
			continue
		}
		if sf.Fill.Coin != matchCoin || sf.Fill.Side != p.Side {
			continue
		}
		delta := sf.Fill.Time - p.HypurrStartMs
		if delta < -detector.FirstFillWindowMs || delta > detector.FirstFillWindowMs {
			continue
		}
		now := time.Now()
		a := &state.ActiveTWAP{
			TwapID:              sf.TwapID,
			Hash:                p.Hash,
			User:                p.User,
			AssetID:             p.AssetID,
			Coin:                p.Coin,
			MarketType:          p.MarketType,
			Side:                p.Side,
			Sz:                  p.Sz,
			Minutes:             p.Minutes,
			Randomize:           p.Randomize,
			ReduceOnly:          p.ReduceOnly,
			StartedAt:           time.UnixMilli(p.HypurrStartMs),
			ExecutedSz:          sz,
			ExecutedNtl:         sz * px,
			TotalNtlAtDetect:    p.TotalNtlAtDetect,
			PublishedMilestones: make(map[int]bool),
			DetectedAt:          p.DetectedAt,
			LastSeenAt:          now,
		}
		rt.store.RemovePending(p.Hash)
		if !rt.store.InsertIfAbsent(a) {
			if existing, ok := rt.store.GetActive(sf.TwapID); ok {
				return existing
			}
			return nil
		}
		if err := rt.repo.Upsert(context.Background(), rt.activeToRow(a, "activated", "", nil)); err != nil {
			slog.Error("twap upsert (started via slice) failed", "twap_id", a.TwapID, "error", err)
		}
		ev := rt.buildEvent(a, 0, "", "", 0, 0, 0, now)
		ev.Pnl = rt.fetchUserPnl(a.User, a.Coin)
		rt.pub.Publish(publisher.KindStarted, ev)
		slog.Info("twap.started", "twap_id", a.TwapID, "user", a.User, "coin", a.Coin, "side", a.Side)
		return a
	}
	return nil
}

func (rt *runtime) applySliceProgress(a *state.ActiveTWAP, sz, px float64, fillTimeMs int64) {
	now := time.Now()
	newExecSz := a.ExecutedSz + sz
	newExecNtl := a.ExecutedNtl + sz*px
	rt.store.UpdateProgress(a.TwapID, newExecSz, newExecNtl, now)
	a.ExecutedSz = newExecSz
	a.ExecutedNtl = newExecNtl
	a.LastSeenAt = now

	rt.pub.Publish(publisher.KindSlice, rt.buildEvent(a, 0, "", "", px, sz, fillTimeMs, now))

	crossed := detector.MilestonesCrossed(newExecSz, a.Sz, a.PublishedMilestones)
	for _, m := range crossed {
		rt.store.MarkMilestone(a.TwapID, m)
		a.PublishedMilestones[m] = true
		rt.pub.Publish(publisher.KindMilestone, rt.buildEvent(a, m, "", "", 0, 0, 0, now))
		slog.Info("twap.milestone", "twap_id", a.TwapID, "milestone", m)
	}

	if err := rt.repo.Upsert(context.Background(), rt.activeToRow(a, "activated", "", nil)); err != nil {
		slog.Error("twap progress upsert failed", "twap_id", a.TwapID, "error", err)
	}
}

func (rt *runtime) onTwapHistory(payload hl.WsUserTwapHistoryPayload) {
	maps := rt.assetMaps.Load()
	for _, entry := range payload.History {
		if entry.Status.Status == "activated" {
			continue
		}
		a := rt.findActiveByHistoryEntry(payload.User, entry, maps)
		if a == nil {
			continue
		}
		execSz, _ := strconv.ParseFloat(entry.State.ExecutedSz, 64)
		execNtl, _ := strconv.ParseFloat(entry.State.ExecutedNtl, 64)
		rt.finalize(a, entry.Status.Status, entry.Status.Description, execSz, execNtl)
	}
}

func (rt *runtime) findActiveByHistoryEntry(user string, entry hl.WsTwapHistory, maps *asset.Maps) *state.ActiveTWAP {
	for _, a := range rt.store.ActiveSnapshot() {
		if a.User != user {
			continue
		}
		matchCoin, ok := maps.MatchName(a.AssetID)
		if !ok {
			continue
		}
		if entry.State.Coin != matchCoin {
			continue
		}
		if entry.State.Side != a.Side {
			continue
		}
		delta := entry.State.Timestamp - a.StartedAt.UnixMilli()
		if delta < 0 {
			delta = -delta
		}
		if delta > 5*detector.FirstFillWindowMs {
			continue
		}
		return a
	}
	return nil
}

func (rt *runtime) finalize(a *state.ActiveTWAP, status, description string, finalExecSz, finalExecNtl float64) {
	if !rt.store.RemoveActive(a.TwapID) {
		return
	}
	now := time.Now()
	if finalExecSz > a.ExecutedSz {
		a.ExecutedSz = finalExecSz
	}
	if finalExecNtl > a.ExecutedNtl {
		a.ExecutedNtl = finalExecNtl
	}
	storedStatus, kind := normalizeFinalStatus(status)
	if storedStatus != status && description == "" {
		description = status
	}

	finalizedAt := now
	row := rt.activeToRow(a, storedStatus, description, &finalizedAt)
	if err := rt.repo.Upsert(context.Background(), row); err != nil {
		slog.Error("twap finalize upsert failed", "twap_id", a.TwapID, "status", status, "error", err)
		rt.store.UpsertActive(a)
		return
	}

	rt.store.MarkFinalized(a.Hash, a.TwapID, now)

	endedAt := a.StartedAt.Add(time.Duration(a.Minutes) * time.Minute)
	stale := now.Sub(endedAt) > staleFinalizeMin*time.Minute
	if !stale {
		rt.pub.Publish(kind, rt.buildEvent(a, 0, storedStatus, description, 0, 0, 0, now))
	}
	slog.Info("twap finalized", "twap_id", a.TwapID, "status", storedStatus, "raw_status", status, "executed_sz", a.ExecutedSz, "sz", a.Sz, "stale", stale)
	rt.maybeUnsubscribe(a.User)
}

func normalizeFinalStatus(status string) (string, string) {
	switch status {
	case "finished":
		return "finished", publisher.KindFinished
	case "terminated":
		return "terminated", publisher.KindTerminated
	case "error":
		return "error", publisher.KindError
	default:
		return "terminated", publisher.KindTerminated
	}
}

func (rt *runtime) finalizeFallback(ctx context.Context, a *state.ActiveTWAP, historyCache map[string][]hl.TwapHistoryEntry) {
	maps := rt.assetMaps.Load()
	history, cached := historyCache[a.User]
	if !cached {
		fetched, err := rt.hlClient.FetchTwapHistory(ctx, a.User)
		if err != nil {
			slog.Error("fallback twapHistory failed", "user", a.User, "error", err)
			return
		}
		history = fetched
		historyCache[a.User] = history
	}
	matchCoin, _ := maps.MatchName(a.AssetID)
	var bestStatus, bestDescription string
	bestStatus = "finished"
	bestDelta := int64(-1)
	for _, e := range history {
		if e.State.Coin != matchCoin || e.State.Side != a.Side {
			continue
		}
		if e.Status.Status == "activated" {
			continue
		}
		delta := e.State.Timestamp - a.StartedAt.UnixMilli()
		if delta < 0 {
			delta = -delta
		}
		if bestDelta < 0 || delta < bestDelta {
			bestDelta = delta
			bestStatus = e.Status.Status
			bestDescription = e.Status.Description
		}
	}
	rt.finalize(a, bestStatus, bestDescription, a.ExecutedSz, a.ExecutedNtl)
}

func (rt *runtime) maybeUnsubscribe(user string) {
	for _, a := range rt.store.ActiveSnapshot() {
		if a.User == user {
			return
		}
	}
	for _, p := range rt.store.PendingSnapshot() {
		if p.User == user {
			return
		}
	}
	rt.wsPool.Unsubscribe(user)
}

func (rt *runtime) publishDetected(p *state.PendingTWAP, now time.Time) {
	mids := *rt.mids.Load()
	maps := rt.assetMaps.Load()
	matchCoin, _ := maps.MatchName(p.AssetID)
	totalNtl := p.Sz * mids[matchCoin]
	side := "buy"
	if p.Side == "A" {
		side = "sell"
	}
	rt.pub.Publish(publisher.KindDetected, publisher.TwapEvent{
		Exchange:    exchange,
		MarketType:  p.MarketType,
		TwapID:      0,
		Hash:        p.Hash,
		User:        p.User,
		Coin:        p.Coin,
		Side:        side,
		Sz:          p.Sz,
		ExecutedSz:  0,
		ExecutedNtl: 0,
		TotalNtl:    totalNtl,
		Minutes:     p.Minutes,
		Randomize:   p.Randomize,
		ReduceOnly:  p.ReduceOnly,
		StartedAt:   p.HypurrStartMs,
		Ts:          now.UnixMilli(),
	})
	slog.Info("twap.detected", "hash", p.Hash, "user", p.User, "coin", p.Coin, "side", p.Side, "sz", p.Sz, "total_ntl", totalNtl)
}

func (rt *runtime) activeToRow(a *state.ActiveTWAP, status, description string, finalizedAt *time.Time) database.TwapRow {
	ms := make([]int, 0, len(a.PublishedMilestones))
	for m := range a.PublishedMilestones {
		ms = append(ms, m)
	}
	sort.Ints(ms)
	return database.TwapRow{
		TwapID:              a.TwapID,
		Hash:                a.Hash,
		UserAddress:         a.User,
		Coin:                a.Coin,
		MarketType:          a.MarketType,
		Side:                a.Side,
		Sz:                  a.Sz,
		Minutes:             a.Minutes,
		Randomize:           a.Randomize,
		ReduceOnly:          a.ReduceOnly,
		StartedAt:           a.StartedAt,
		ExecutedSz:          a.ExecutedSz,
		ExecutedNtl:         a.ExecutedNtl,
		TotalNtlAtDetect:    a.TotalNtlAtDetect,
		Status:              status,
		Description:         description,
		PublishedMilestones: ms,
		DetectedAt:          a.DetectedAt,
		LastSeenAt:          a.LastSeenAt,
		FinalizedAt:         finalizedAt,
	}
}

func (rt *runtime) buildEvent(a *state.ActiveTWAP, milestone int, reason, description string, slicePx, sliceSz float64, sliceTimeMs int64, now time.Time) publisher.TwapEvent {
	mids := *rt.mids.Load()
	totalNtl := a.Sz * mids[a.Coin]
	side := "buy"
	if a.Side == "A" {
		side = "sell"
	}
	return publisher.TwapEvent{
		Exchange:    exchange,
		MarketType:  a.MarketType,
		TwapID:      a.TwapID,
		Hash:        a.Hash,
		User:        a.User,
		Coin:        a.Coin,
		Side:        side,
		Sz:          a.Sz,
		ExecutedSz:  a.ExecutedSz,
		ExecutedNtl: a.ExecutedNtl,
		TotalNtl:    totalNtl,
		Minutes:     a.Minutes,
		Randomize:   a.Randomize,
		ReduceOnly:  a.ReduceOnly,
		StartedAt:   a.StartedAt.UnixMilli(),
		Milestone:   milestone,
		Reason:      reason,
		Description: description,
		SlicePx:     slicePx,
		SliceSz:     sliceSz,
		SliceTime:   sliceTimeMs,
		Ts:          now.UnixMilli(),
	}
}

func (rt *runtime) fetchUserPnl(user, coin string) float64 {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	st, err := rt.hlClient.FetchClearinghouseState(ctx, user)
	if err != nil {
		slog.Warn("fetch clearinghouse state for pnl failed", "user", user, "coin", coin, "error", err)
		return 0
	}
	for _, ap := range st.AssetPositions {
		if ap.Position.Coin != coin {
			continue
		}
		v, err := strconv.ParseFloat(ap.Position.UnrealizedPnl, 64)
		if err != nil {
			return 0
		}
		return v
	}
	return 0
}

func parseProxyList(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
