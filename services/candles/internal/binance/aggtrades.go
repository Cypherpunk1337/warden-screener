package binance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

var bannedUntilRe = regexp.MustCompile(`banned until (\d+)`)

type subwindowFetchResult struct {
	trades   []RestAggTrade
	requests int
}

type RestAggTrade struct {
	A int64  `json:"a"`
	P string `json:"p"`
	Q string `json:"q"`
	F int64  `json:"f"`
	L int64  `json:"l"`
	T int64  `json:"T"`
	M bool   `json:"m"`
}

type ServiceConfig struct {
	AggTradesURL            string
	PingURL                 string
	WeightLimitPerMin       int
	WeightSafetyRatio       float64
	SoftCooldown            time.Duration
	HardCooldown            time.Duration
	SlowProxyCooldown       time.Duration
	KeepAliveInterval       time.Duration
	MaxWait                 time.Duration
	HedgeAfter              time.Duration
	MaxWindowMs             int64
	SubwindowMs             int64
	MaxParallel             int
	MaxRequestsPerSubwindow int
	MaxRetriesPerRequest    int
}

type Service struct {
	client *ProxyClient
	cfg    ServiceConfig
	sf     singleflight.Group
	subSF  singleflight.Group
	cache  *Cache
}

func NewService(client *ProxyClient, cfg ServiceConfig, cache *Cache) *Service {
	return &Service{client: client, cfg: cfg, cache: cache}
}

func (s *Service) WarmUp(ctx context.Context) {
	if s.cfg.PingURL == "" {
		return
	}
	s.client.WarmUp(ctx, s.cfg.PingURL)
}

func (s *Service) StartKeepAlive(ctx context.Context) {
	if s.cfg.PingURL == "" || s.cfg.KeepAliveInterval <= 0 {
		return
	}
	go func() {
		t := time.NewTicker(s.cfg.KeepAliveInterval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				s.client.WarmUp(ctx, s.cfg.PingURL)
			}
		}
	}()
}

var (
	ErrSymbolRequired = errors.New("symbol required")
	ErrInvalidRange   = errors.New("invalid time range")
	ErrWindowTooLarge = errors.New("window too large")
	ErrRateLimited    = errors.New("binance rate limited")
)

type WindowParams struct {
	Symbol        string
	FromMs        int64
	ToMs          int64
	BoundaryAggID int64
	HasBoundary   bool
}

func (s *Service) FetchWindow(ctx context.Context, p WindowParams) ([]RestAggTrade, error) {
	if p.Symbol == "" {
		return nil, ErrSymbolRequired
	}
	if p.FromMs <= 0 || p.ToMs <= 0 || p.ToMs <= p.FromMs {
		return nil, ErrInvalidRange
	}
	if s.cfg.MaxWindowMs > 0 && p.ToMs-p.FromMs > s.cfg.MaxWindowMs {
		return nil, ErrWindowTooLarge
	}

	key := windowKey(p)
	res, err, _ := s.sf.Do(key, func() (interface{}, error) {
		return s.fetchWindowDirect(ctx, p)
	})
	if err != nil {
		return nil, err
	}
	return res.([]RestAggTrade), nil
}

func windowKey(p WindowParams) string {
	var b strings.Builder
	b.WriteString(strings.ToUpper(p.Symbol))
	b.WriteByte('|')
	b.WriteString(strconv.FormatInt(p.FromMs, 10))
	b.WriteByte('|')
	b.WriteString(strconv.FormatInt(p.ToMs, 10))
	if p.HasBoundary {
		b.WriteByte('|')
		b.WriteString(strconv.FormatInt(p.BoundaryAggID, 10))
	}
	return b.String()
}

func (s *Service) fetchWindowDirect(ctx context.Context, p WindowParams) ([]RestAggTrade, error) {
	subs := splitSubwindows(p.FromMs, p.ToMs, s.cfg.SubwindowMs)
	parallel := s.cfg.MaxParallel
	if parallel <= 0 {
		parallel = 1
	}
	if parallel > len(subs) {
		parallel = len(subs)
	}

	startedAt := time.Now()
	results := make([][]RestAggTrade, len(subs))
	errs := make([]error, len(subs))
	reqCounts := make([]int, len(subs))

	keys := make([]string, len(subs))
	for i := range subs {
		keys[i] = subwindowKey("binance", "futures", p.Symbol, subs[i][0], subs[i][1])
	}
	cached := s.cache.MGet(ctx, keys)
	cacheHits := 0
	for i, k := range keys {
		if trades, ok := cached[k]; ok {
			results[i] = trades
			cacheHits++
		}
	}

	sem := make(chan struct{}, parallel)
	var wg sync.WaitGroup
	for i := range subs {
		if results[i] != nil {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int) {
			defer wg.Done()
			defer func() { <-sem }()
			key := keys[idx]
			res, err, _ := s.subSF.Do(key, func() (interface{}, error) {
				trades, reqs, err := s.fetchSubwindow(ctx, p.Symbol, subs[idx][0], subs[idx][1])
				if err != nil {
					return subwindowFetchResult{trades: trades, requests: reqs}, err
				}
				ttl := s.cache.TTLFor(subs[idx][1])
				if ttl > 0 {
					s.cache.Set(ctx, key, trades, ttl)
				}
				return subwindowFetchResult{trades: trades, requests: reqs}, nil
			})
			if err != nil {
				errs[idx] = err
				return
			}
			r := res.(subwindowFetchResult)
			results[idx] = r.trades
			reqCounts[idx] = r.requests
		}(i)
	}
	wg.Wait()

	totalReqs := 0
	for _, n := range reqCounts {
		totalReqs += n
	}
	slog.Info("binance window done",
		"symbol", p.Symbol,
		"window_ms", p.ToMs-p.FromMs,
		"subs", len(subs),
		"cache_hits", cacheHits,
		"parallel", parallel,
		"total_requests", totalReqs,
		"elapsed_ms", time.Since(startedAt).Milliseconds(),
	)

	for _, e := range errs {
		if e != nil {
			return nil, e
		}
	}

	total := 0
	for _, r := range results {
		total += len(r)
	}
	merged := make([]RestAggTrade, 0, total)
	for _, r := range results {
		merged = append(merged, r...)
	}

	sort.Slice(merged, func(i, j int) bool { return merged[i].A < merged[j].A })

	if p.HasBoundary {
		filtered := merged[:0]
		for _, t := range merged {
			if t.A >= p.BoundaryAggID {
				continue
			}
			filtered = append(filtered, t)
		}
		merged = filtered
	}

	dedup := merged[:0]
	var lastID int64 = -1
	for _, t := range merged {
		if t.A == lastID {
			continue
		}
		dedup = append(dedup, t)
		lastID = t.A
	}
	return dedup, nil
}

func splitSubwindows(fromMs, toMs, subwindowMs int64) [][2]int64 {
	if subwindowMs <= 0 {
		return [][2]int64{{fromMs, toMs}}
	}
	alignedFrom := (fromMs / subwindowMs) * subwindowMs
	alignedTo := ((toMs + subwindowMs - 1) / subwindowMs) * subwindowMs
	if alignedTo-alignedFrom <= subwindowMs {
		return [][2]int64{{alignedFrom, alignedTo}}
	}
	subs := make([][2]int64, 0, (alignedTo-alignedFrom)/subwindowMs)
	for cur := alignedFrom; cur < alignedTo; cur += subwindowMs {
		subs = append(subs, [2]int64{cur, cur + subwindowMs})
	}
	return subs
}

const aggTradesLimit = 1000

func (s *Service) fetchSubwindow(ctx context.Context, symbol string, fromMs, toMs int64) ([]RestAggTrade, int, error) {
	out := make([]RestAggTrade, 0, aggTradesLimit)

	q := url.Values{}
	q.Set("symbol", strings.ToUpper(symbol))
	q.Set("startTime", strconv.FormatInt(fromMs, 10))
	q.Set("endTime", strconv.FormatInt(toMs, 10))
	q.Set("limit", strconv.Itoa(aggTradesLimit))

	first, err := s.fetchOnce(ctx, q)
	if err != nil {
		return nil, 0, err
	}
	out = append(out, first...)
	if len(first) < aggTradesLimit {
		return out, 1, nil
	}

	requests := 1
	lastID := first[len(first)-1].A

	for {
		if s.cfg.MaxRequestsPerSubwindow > 0 && requests >= s.cfg.MaxRequestsPerSubwindow {
			slog.Warn("binance subwindow request cap hit", "symbol", symbol, "from", fromMs, "to", toMs, "requests", requests)
			break
		}
		q2 := url.Values{}
		q2.Set("symbol", strings.ToUpper(symbol))
		q2.Set("fromId", strconv.FormatInt(lastID+1, 10))
		q2.Set("limit", strconv.Itoa(aggTradesLimit))

		chunk, err := s.fetchOnce(ctx, q2)
		if err != nil {
			return nil, requests, err
		}
		if len(chunk) == 0 {
			break
		}
		stopHere := false
		appended := 0
		for _, t := range chunk {
			if t.T > toMs {
				stopHere = true
				break
			}
			out = append(out, t)
			appended++
		}
		requests++
		if stopHere {
			break
		}
		if len(chunk) < aggTradesLimit {
			break
		}
		lastID = chunk[len(chunk)-1].A
		if appended == 0 {
			break
		}
	}

	return out, requests, nil
}

func (s *Service) fetchOnce(ctx context.Context, q url.Values) ([]RestAggTrade, error) {
	fullURL := s.cfg.AggTradesURL + "?" + q.Encode()
	attempts := s.cfg.MaxRetriesPerRequest + 1
	if attempts < 1 {
		attempts = 1
	}
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		start := time.Now()
		res, p, err := s.doGetWithHedge(ctx, fullURL)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, ErrRateLimited) {
				return nil, err
			}
			p.markCooldown(time.Now().Add(s.cfg.SlowProxyCooldown))
			slog.Warn("binance aggtrades net error", "via", p.label, "elapsed_ms", time.Since(start).Milliseconds(), "error", err, "attempt", attempt+1)
			lastErr = fmt.Errorf("binance aggtrades request: %w", err)
			continue
		}
		switch {
		case res.status == 200:
			s.applyWeightThrottle(p, res.headers)
			var trades []RestAggTrade
			if err := json.Unmarshal(res.body, &trades); err != nil {
				lastErr = fmt.Errorf("binance aggtrades decode via %s: %w", p.label, err)
				continue
			}
			return trades, nil
		case res.status == 418 || res.status == 429:
			cooldownUntil, source := decideCooldown(res.headers, res.body, s.cfg.HardCooldown)
			p.markCooldown(cooldownUntil)
			slog.Warn("binance aggtrades rate-limited",
				"status", res.status,
				"via", res.label,
				"until", cooldownUntil.Format(time.RFC3339),
				"in", time.Until(cooldownUntil),
				"source", source,
			)
			lastErr = fmt.Errorf("%w: status %d via %s", ErrRateLimited, res.status, res.label)
			continue
		default:
			p.markCooldown(time.Now().Add(s.cfg.SlowProxyCooldown))
			lastErr = fmt.Errorf("binance aggtrades: status %d via %s body=%s", res.status, res.label, truncate(res.body, 200))
			continue
		}
	}
	return nil, lastErr
}

func (s *Service) applyWeightThrottle(p *proxyEntry, headers http.Header) {
	if s.cfg.WeightLimitPerMin <= 0 || s.cfg.WeightSafetyRatio <= 0 {
		return
	}
	raw := headers.Get("X-Mbx-Used-Weight-1m")
	if raw == "" {
		raw = headers.Get("X-Mbx-Used-Weight")
	}
	if raw == "" {
		return
	}
	used, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return
	}
	threshold := int(float64(s.cfg.WeightLimitPerMin) * s.cfg.WeightSafetyRatio)
	if used < threshold {
		return
	}
	p.markCooldown(time.Now().Add(s.cfg.SoftCooldown))
	slog.Info("binance proxy soft-throttled", "via", p.label, "used_weight_1m", used, "threshold", threshold, "cooldown", s.cfg.SoftCooldown)
}

type hedgeResult struct {
	res *httpResult
	p   *proxyEntry
	err error
}

func (s *Service) doGetWithHedge(ctx context.Context, fullURL string) (*httpResult, *proxyEntry, error) {
	p1, err := s.client.acquire(ctx, s.cfg.MaxWait)
	if err != nil {
		return nil, p1, err
	}
	if s.cfg.HedgeAfter <= 0 || s.client.PoolSize() == 1 {
		return s.client.doGetVia(ctx, p1, fullURL)
	}

	rctx, cancel := context.WithCancel(ctx)
	defer cancel()

	ch := make(chan hedgeResult, 2)
	go func() {
		res, p, err := s.client.doGetVia(rctx, p1, fullURL)
		ch <- hedgeResult{res, p, err}
	}()

	timer := time.NewTimer(s.cfg.HedgeAfter)
	defer timer.Stop()

	inflight := 1
	hedgeLaunched := false
	var firstResult *hedgeResult

	for inflight > 0 {
		select {
		case r := <-ch:
			inflight--
			if r.err == nil && r.res != nil && r.res.status == 200 {
				return r.res, r.p, r.err
			}
			if firstResult == nil {
				rCopy := r
				firstResult = &rCopy
			}
		case <-timer.C:
			if !hedgeLaunched {
				hedgeLaunched = true
				p2 := s.client.selectProxyExcluding(p1)
				go func() {
					res, p, err := s.client.doGetVia(rctx, p2, fullURL)
					ch <- hedgeResult{res, p, err}
				}()
				inflight++
				slog.Debug("binance hedge launched", "primary", p1.label, "hedge", p2.label)
			}
		case <-rctx.Done():
			return nil, p1, rctx.Err()
		}
	}

	if firstResult != nil {
		return firstResult.res, firstResult.p, firstResult.err
	}
	return nil, p1, errors.New("hedge: no result")
}

func parseRetryAfter(h http.Header) time.Duration {
	v := h.Get("Retry-After")
	if v == "" {
		return 0
	}
	sec, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || sec <= 0 {
		return 0
	}
	return time.Duration(sec) * time.Second
}

func parseBannedUntilMs(body []byte) int64 {
	var msg struct {
		Msg string `json:"msg"`
	}
	if err := json.Unmarshal(body, &msg); err != nil || msg.Msg == "" {
		return 0
	}
	m := bannedUntilRe.FindStringSubmatch(msg.Msg)
	if len(m) < 2 {
		return 0
	}
	ts, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil || ts <= 0 {
		return 0
	}
	return ts
}

func decideCooldown(headers http.Header, body []byte, fallback time.Duration) (time.Time, string) {
	now := time.Now()
	if ts := parseBannedUntilMs(body); ts > 0 {
		until := time.UnixMilli(ts)
		if until.After(now) {
			return until, "body:banned_until"
		}
	}
	if d := parseRetryAfter(headers); d > 0 {
		return now.Add(d), "header:retry_after"
	}
	return now.Add(fallback), "fallback"
}

func truncate(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	return string(b[:n]) + "..."
}
