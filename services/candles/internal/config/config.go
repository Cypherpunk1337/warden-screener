package config

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Jagerente/gocfg"
)

type Config struct {
	GateCandleReconcileDelaySec        int    `env:"GATE_CANDLE_RECONCILE_DELAY_SEC"`
	KucoinCandleReconcileDelaySec      int    `env:"KUCOIN_CANDLE_RECONCILE_DELAY_SEC,omitempty"`
	HyperliquidCandleReconcileDelaySec int    `env:"HYPERLIQUID_CANDLE_RECONCILE_DELAY_SEC,omitempty"`
	HyperliquidBackfillRequestsPerMin  int    `env:"HYPERLIQUID_BACKFILL_REQUESTS_PER_MIN,omitempty"`
	DatabaseURL                        string `env:"DATABASE_URL"`
	NatsURL                            string `env:"NATS_URL"`
	SymbolsAPIURL                      string `env:"SYMBOLS_API_URL"`
	Exchange                           string `env:"EXCHANGE"`
	MarketType                         string `env:"MARKET_TYPE"`
	BaseURL                            string `env:"BASE_URL"`
	WsURL                              string `env:"WS_URL"`
	WsIntervals                        string `env:"WS_INTERVALS"`
	StoreIntervals                     string `env:"STORE_INTERVALS"`
	SymbolsPerConnection               int    `env:"SYMBOLS_PER_CONNECTION"`
	CandleWriteWorkers                 int    `env:"CANDLE_WRITE_WORKERS"`
	CandleWriteQueueSize               int    `env:"CANDLE_WRITE_QUEUE_SIZE"`
	CandleWriteBatchDelayMs            int    `env:"CANDLE_WRITE_BATCH_DELAY_MS"`
	CandleTrimIntervalSeconds          int    `env:"CANDLE_TRIM_INTERVAL_SECONDS"`

	BackfillProxies              string  `env:"BACKFILL_PROXIES,omitempty"`
	BackfillRequestIntervalMs    int     `env:"BACKFILL_REQUEST_INTERVAL_MS"`
	BackfillMaxParallel          int     `env:"BACKFILL_MAX_PARALLEL"`
	BackfillHTTPTimeoutSec       int     `env:"BACKFILL_HTTP_TIMEOUT_SEC"`
	BackfillMaxRetriesPerRequest int     `env:"BACKFILL_MAX_RETRIES_PER_REQUEST"`
	BackfillSlowProxyCooldownSec int     `env:"BACKFILL_SLOW_PROXY_COOLDOWN_SEC"`
	BackfillRateLimitCooldownSec int     `env:"BACKFILL_RATE_LIMIT_COOLDOWN_SEC"`
	BackfillWeightLimitPerMin    int     `env:"BACKFILL_WEIGHT_LIMIT_PER_MIN"`
	BackfillWeightSafetyRatio    float64 `env:"BACKFILL_WEIGHT_SAFETY_RATIO"`
	BackfillWeightCooldownSec    int     `env:"BACKFILL_WEIGHT_COOLDOWN_SEC"`
}

type StoreInterval struct {
	Interval   string
	IntervalMs int64
	WindowSize int
	RollupFrom string
}

func FromEnv() (Config, error) {
	var config Config
	if err := gocfg.NewDefault().Unmarshal(&config); err != nil {
		return Config{}, err
	}
	if config.CandleWriteWorkers < 1 || config.CandleWriteQueueSize < 1 {
		return Config{}, fmt.Errorf("CANDLE_WRITE_WORKERS and CANDLE_WRITE_QUEUE_SIZE must be positive")
	}
	if config.CandleWriteBatchDelayMs < 0 {
		return Config{}, fmt.Errorf("CANDLE_WRITE_BATCH_DELAY_MS must not be negative")
	}
	if config.CandleTrimIntervalSeconds <= 0 {
		return Config{}, fmt.Errorf("CANDLE_TRIM_INTERVAL_SECONDS must be positive")
	}
	if config.Exchange == "gate" && config.MarketType == "spot" && config.GateCandleReconcileDelaySec <= 0 {
		return Config{}, fmt.Errorf("GATE_CANDLE_RECONCILE_DELAY_SEC must be positive")
	}
	if config.Exchange == "kucoin" && config.KucoinCandleReconcileDelaySec <= 0 {
		return Config{}, fmt.Errorf("KUCOIN_CANDLE_RECONCILE_DELAY_SEC must be positive")
	}
	if config.Exchange == "hyperliquid" && config.HyperliquidCandleReconcileDelaySec <= 0 {
		return Config{}, fmt.Errorf("HYPERLIQUID_CANDLE_RECONCILE_DELAY_SEC must be positive")
	}
	if config.Exchange == "hyperliquid" && config.HyperliquidBackfillRequestsPerMin <= 0 {
		return Config{}, fmt.Errorf("HYPERLIQUID_BACKFILL_REQUESTS_PER_MIN must be positive")
	}
	return config, nil
}

func (c Config) ParsedWsIntervals() ([]string, error) {
	parts := strings.Split(c.WsIntervals, ",")
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if _, err := IntervalMs(p); err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("WS_INTERVALS is empty")
	}
	return result, nil
}

func (c Config) ParsedStoreIntervals() ([]StoreInterval, error) {
	wsIntervals, err := c.ParsedWsIntervals()
	if err != nil {
		return nil, err
	}
	streamed := make(map[string]struct{}, len(wsIntervals))
	for _, i := range wsIntervals {
		streamed[i] = struct{}{}
	}

	parts := strings.Split(c.StoreIntervals, ",")
	result := make([]StoreInterval, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		kv := strings.SplitN(p, ":", 2)
		if len(kv) != 2 {
			return nil, fmt.Errorf("invalid store interval %q, want interval:window", p)
		}
		interval := strings.TrimSpace(kv[0])
		intervalMs, err := IntervalMs(interval)
		if err != nil {
			return nil, err
		}
		window, err := strconv.Atoi(strings.TrimSpace(kv[1]))
		if err != nil || window < 1 {
			return nil, fmt.Errorf("invalid window in %q", p)
		}
		result = append(result, StoreInterval{Interval: interval, IntervalMs: intervalMs, WindowSize: window})
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("STORE_INTERVALS is empty")
	}

	for i := range result {
		if _, ok := streamed[result[i].Interval]; ok {
			continue
		}
		source, err := rollupSource(result[i], result, streamed)
		if err != nil {
			return nil, err
		}
		result[i].RollupFrom = source
	}
	return result, nil
}

func rollupSource(target StoreInterval, stored []StoreInterval, streamed map[string]struct{}) (string, error) {
	best := ""
	var bestMs int64
	for _, candidate := range stored {
		if _, ok := streamed[candidate.Interval]; !ok {
			continue
		}
		if candidate.IntervalMs >= target.IntervalMs || target.IntervalMs%candidate.IntervalMs != 0 {
			continue
		}
		if candidate.IntervalMs > bestMs {
			best = candidate.Interval
			bestMs = candidate.IntervalMs
		}
	}
	if best == "" {
		return "", fmt.Errorf("interval %s is neither streamed nor rollupable from a stored streamed interval", target.Interval)
	}
	return best, nil
}

func IntervalMs(interval string) (int64, error) {
	if len(interval) < 2 {
		return 0, fmt.Errorf("invalid interval %q", interval)
	}
	value, err := strconv.ParseInt(interval[:len(interval)-1], 10, 64)
	if err != nil || value < 1 {
		return 0, fmt.Errorf("invalid interval %q", interval)
	}
	switch interval[len(interval)-1] {
	case 'm':
		return value * 60_000, nil
	case 'h':
		return value * 3_600_000, nil
	case 'd':
		return value * 86_400_000, nil
	}
	return 0, fmt.Errorf("invalid interval %q", interval)
}
