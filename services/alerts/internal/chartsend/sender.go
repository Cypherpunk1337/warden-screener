package chartsend

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"
	"unicode/utf8"

	"warden/services/alerts/internal/chartimg"
	"warden/services/alerts/internal/prefs"
	"warden/services/alerts/internal/telegram"
)

const captionLimit = 1024

var (
	errCooldown      = errors.New("chartsend: exchange in cooldown")
	errPhotoDisabled = errors.New("chartsend: photo disabled for event")

	intervalMillis = map[string]int64{
		"1m":  60_000,
		"5m":  300_000,
		"15m": 900_000,
		"1h":  3_600_000,
		"4h":  14_400_000,
	}

	marketLabels = map[string]string{
		"binance:futures":     "Binance Futures",
		"binance:spot":        "Binance Spot",
		"bybit:linear":        "Bybit Linear",
		"bybit:spot":          "Bybit Spot",
		"okx:swap":            "OKX Swap",
		"okx:spot":            "OKX Spot",
		"gate:futures":        "Gate Futures",
		"gate:spot":           "Gate Spot",
		"aster:futures":       "Aster Futures",
		"aster:spot":          "Aster Spot",
		"bitget:futures":      "Bitget Futures",
		"bitget:spot":         "Bitget Spot",
		"kucoin:futures":      "KuCoin Futures",
		"kucoin:spot":         "KuCoin Spot",
		"hyperliquid:futures": "Hyperliquid",
	}
)

type Config struct {
	Interval       string
	Limit          int
	FetchTimeout   time.Duration
	CacheTTL       time.Duration
	ErrorCooldown  time.Duration
	MaxConcurrency int
	Hosts          Hosts
}

type Request struct {
	Exchange string
	Market   string
	Symbol   string
	Interval string
	Price    float64
	Lines    []chartimg.PriceLine
	Bands    []chartimg.PriceBand
	Trends   []chartimg.TrendLine
	Markers  []chartimg.Marker
}

type fetchFunc func(ctx context.Context, exchange, market, symbol, interval string) ([]chartimg.Candle, error)

type cacheEntry struct {
	once    sync.Once
	expires time.Time
	candles []chartimg.Candle
	err     error
}

type Sender struct {
	bot   *telegram.Bot
	cfg   Config
	fetch fetchFunc
	slots chan struct{}

	mu       sync.Mutex
	cache    map[string]*cacheEntry
	cooldown map[string]time.Time
}

type Photo struct {
	sender *Sender
	req    Request
	at     int64

	mu       sync.Mutex
	variants map[string]*variant
}

type variant struct {
	once sync.Once
	data []byte

	mu       sync.Mutex
	fileID   string
	disabled bool
}

func New(bot *telegram.Bot, cfg Config) (*Sender, error) {
	if _, ok := intervalMillis[cfg.Interval]; !ok {
		return nil, fmt.Errorf("unsupported chart interval %q", cfg.Interval)
	}
	if cfg.Limit <= 0 || cfg.FetchTimeout <= 0 || cfg.CacheTTL <= 0 || cfg.ErrorCooldown <= 0 || cfg.MaxConcurrency <= 0 {
		return nil, errors.New("CHART_CANDLE_LIMIT, CHART_FETCH_TIMEOUT, CHART_CACHE_TTL, CHART_ERROR_COOLDOWN and CHART_MAX_CONCURRENCY must be positive")
	}
	return &Sender{
		bot:      bot,
		cfg:      cfg,
		fetch:    newMarkets(cfg).fetch,
		slots:    make(chan struct{}, cfg.MaxConcurrency),
		cache:    make(map[string]*cacheEntry),
		cooldown: make(map[string]time.Time),
	}, nil
}

func (s *Sender) Prepare(req Request) *Photo {
	return &Photo{sender: s, req: req, at: time.Now().UnixMilli(), variants: make(map[string]*variant)}
}

func (s *Sender) resolveInterval(userInterval, eventInterval string) string {
	for _, candidate := range []string{userInterval, eventInterval} {
		if _, ok := intervalMillis[candidate]; ok {
			return candidate
		}
	}
	return s.cfg.Interval
}

func (p *Photo) variant(interval string) *variant {
	p.mu.Lock()
	defer p.mu.Unlock()
	v, ok := p.variants[interval]
	if !ok {
		v = &variant{}
		p.variants[interval] = v
	}
	return v
}

func (p *Photo) Send(ctx context.Context, chatID int64, pref prefs.ChartPref, html string) error {
	bot := p.sender.bot
	if !pref.Enabled || utf8.RuneCountInString(html) > captionLimit {
		return bot.SendHTML(ctx, chatID, html)
	}
	interval := p.sender.resolveInterval(pref.Interval, p.req.Interval)
	v := p.variant(interval)
	data := p.load(v, interval)
	if data == nil {
		return bot.SendHTML(ctx, chatID, html)
	}
	err := p.sender.sendPhoto(ctx, v, chatID, data, html)
	if err == nil {
		return nil
	}
	if telegram.IsForbidden(err) {
		return err
	}
	if !errors.Is(err, errPhotoDisabled) {
		slog.Warn("chart photo send failed, sending text", "symbol", p.req.Symbol, "exchange", p.req.Exchange, "error", err)
	}
	return bot.SendHTML(ctx, chatID, html)
}

func (s *Sender) sendPhoto(ctx context.Context, v *variant, chatID int64, data []byte, html string) error {
	v.mu.Lock()
	if v.disabled {
		v.mu.Unlock()
		return errPhotoDisabled
	}
	if v.fileID != "" {
		fileID := v.fileID
		v.mu.Unlock()
		return s.bot.SendPhotoByID(ctx, chatID, fileID, html)
	}
	defer v.mu.Unlock()
	fileID, err := s.bot.SendPhoto(ctx, chatID, data, html)
	if err != nil {
		if !telegram.IsForbidden(err) {
			v.disabled = true
		}
		return err
	}
	v.fileID = fileID
	return nil
}

func (p *Photo) load(v *variant, interval string) []byte {
	v.once.Do(func() {
		s := p.sender
		ctx, cancel := context.WithTimeout(context.Background(), s.cfg.FetchTimeout)
		defer cancel()

		select {
		case s.slots <- struct{}{}:
			defer func() { <-s.slots }()
		case <-ctx.Done():
			slog.Warn("chart skipped, no free render slot", "symbol", p.req.Symbol, "exchange", p.req.Exchange)
			return
		}

		intervalMs := intervalMillis[interval]
		candles, err := s.candles(ctx, p.req.Exchange, p.req.Market, p.req.Symbol, interval)
		if err != nil {
			if !errors.Is(err, errCooldown) {
				slog.Warn("chart candles fetch failed", "symbol", p.req.Symbol, "exchange", p.req.Exchange, "market", p.req.Market, "interval", interval, "error", err)
			}
			return
		}
		candles = withPrice(candles, p.req.Price, p.at, intervalMs)
		data, err := chartimg.Render(chartimg.Chart{
			Title:      title(p.req, interval),
			IntervalMs: intervalMs,
			Candles:    candles,
			Lines:      p.req.Lines,
			Bands:      p.req.Bands,
			Trends:     p.req.Trends,
			Markers:    alignMarkers(p.req.Markers, candles, intervalMs),
		})
		if err != nil {
			slog.Warn("chart render failed", "symbol", p.req.Symbol, "exchange", p.req.Exchange, "error", err)
			return
		}
		v.data = data
	})
	return v.data
}

func title(req Request, interval string) string {
	label, ok := marketLabels[req.Exchange+":"+req.Market]
	if !ok {
		label = req.Exchange + " " + req.Market
	}
	return req.Symbol + " · " + label + " · " + interval
}

func withPrice(candles []chartimg.Candle, price float64, atMs, intervalMs int64) []chartimg.Candle {
	if price <= 0 || len(candles) == 0 {
		return candles
	}
	last := candles[len(candles)-1]
	openTime := atMs / intervalMs * intervalMs
	switch {
	case openTime == last.OpenTime:
		out := slices.Clone(candles)
		out[len(out)-1] = chartimg.Candle{
			OpenTime:    last.OpenTime,
			Open:        last.Open,
			High:        max(last.High, price),
			Low:         min(last.Low, price),
			Close:       price,
			QuoteVolume: last.QuoteVolume,
		}
		return out
	case openTime > last.OpenTime:
		return append(slices.Clone(candles), chartimg.Candle{
			OpenTime: openTime,
			Open:     last.Close,
			High:     max(last.Close, price),
			Low:      min(last.Close, price),
			Close:    price,
		})
	}
	return candles
}

func alignMarkers(markers []chartimg.Marker, candles []chartimg.Candle, intervalMs int64) []chartimg.Marker {
	if len(candles) == 0 {
		return nil
	}
	last := candles[len(candles)-1].OpenTime
	aligned := slices.Clone(markers)
	for i := range aligned {
		openTime := aligned[i].OpenTime / intervalMs * intervalMs
		if aligned[i].OpenTime == 0 || openTime > last {
			openTime = last
		}
		aligned[i].OpenTime = openTime
	}
	return aligned
}

func (s *Sender) candles(ctx context.Context, exchange, market, symbol, interval string) ([]chartimg.Candle, error) {
	key := exchange + ":" + market + ":" + symbol + ":" + interval
	now := time.Now()

	s.mu.Lock()
	entry, ok := s.cache[key]
	if !ok || now.After(entry.expires) {
		if until, cooling := s.cooldown[exchange]; cooling && now.Before(until) {
			s.mu.Unlock()
			return nil, errCooldown
		}
		for cached, candidate := range s.cache {
			if now.After(candidate.expires) {
				delete(s.cache, cached)
			}
		}
		entry = &cacheEntry{expires: now.Add(s.cfg.CacheTTL)}
		s.cache[key] = entry
	}
	s.mu.Unlock()

	entry.once.Do(func() {
		entry.candles, entry.err = s.fetch(ctx, exchange, market, symbol, interval)
		if entry.err != nil {
			s.mu.Lock()
			s.cooldown[exchange] = time.Now().Add(s.cfg.ErrorCooldown)
			s.mu.Unlock()
		}
	})
	return entry.candles, entry.err
}
