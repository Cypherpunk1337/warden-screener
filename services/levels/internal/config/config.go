package config

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Jagerente/gocfg"
)

type Config struct {
	PprofAddr             string  `env:"PPROF_ADDR,omitempty"`
	DatabaseURL           string  `env:"DATABASE_URL"`
	NatsURL               string  `env:"NATS_URL"`
	SymbolsAPIURL         string  `env:"SYMBOLS_API_URL"`
	CandlesAPIURL         string  `env:"CANDLES_API_URL"`
	Exchange              string  `env:"EXCHANGE"`
	MarketType            string  `env:"MARKET_TYPE"`
	Timeframes            string  `env:"TIMEFRAMES"`
	TrendTimeframes       string  `env:"TREND_TIMEFRAMES"`
	WindowSize            int     `env:"WINDOW_SIZE"`
	TrendWindowSize       int     `env:"TREND_WINDOW_SIZE"`
	TrendTolerancePct     float64 `env:"TREND_TOLERANCE_PCT"`
	TrendMinPoints        int     `env:"TREND_MIN_POINTS"`
	TrendZigzagPct        float64 `env:"TREND_ZIGZAG_PCT"`
	TrendMaxPerSide       int     `env:"TREND_MAX_PER_SIDE"`
	TrendMinBars          int     `env:"TREND_MIN_BARS"`
	ColdStartConcurrency  int     `env:"COLD_START_CONCURRENCY"`
	PriceFlushSeconds     float64 `env:"PRICE_FLUSH_SECONDS"`
	ColdStartBatchSymbols int     `env:"COLD_START_BATCH_SYMBOLS"`
}

type Timeframe struct {
	Interval     string
	IntervalMs   int64
	TolerancePct float64
	Lookback     int
	Exclude      int
}

func FromEnv() (Config, error) {
	var config Config
	if err := gocfg.NewDefault().Unmarshal(&config); err != nil {
		return Config{}, err
	}
	return config, nil
}

func (c Config) ParsedTimeframes() ([]Timeframe, error) {
	return ParseTimeframes(c.Timeframes)
}

func ParseTimeframes(raw string) ([]Timeframe, error) {
	parts := strings.Split(raw, ",")
	result := make([]Timeframe, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		fields := strings.Split(p, ":")
		if len(fields) != 4 {
			return nil, fmt.Errorf("invalid timeframe entry %q, want interval:tolerance:lookback:exclude", p)
		}
		interval := strings.TrimSpace(fields[0])
		intervalMs, err := IntervalMs(interval)
		if err != nil {
			return nil, err
		}
		tol, err := strconv.ParseFloat(strings.TrimSpace(fields[1]), 64)
		if err != nil || tol <= 0 {
			return nil, fmt.Errorf("invalid tolerance in %q", p)
		}
		lookback, err := strconv.Atoi(strings.TrimSpace(fields[2]))
		if err != nil || lookback < 1 {
			return nil, fmt.Errorf("invalid lookback in %q", p)
		}
		exclude, err := strconv.Atoi(strings.TrimSpace(fields[3]))
		if err != nil || exclude < 1 {
			return nil, fmt.Errorf("invalid exclude in %q", p)
		}
		result = append(result, Timeframe{
			Interval:     interval,
			IntervalMs:   intervalMs,
			TolerancePct: tol,
			Lookback:     lookback,
			Exclude:      exclude,
		})
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("TIMEFRAMES is empty")
	}
	return result, nil
}

func (c Config) ParsedTrendTimeframes() ([]string, error) {
	parts := strings.Split(c.TrendTimeframes, ",")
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
		return nil, fmt.Errorf("TREND_TIMEFRAMES is empty")
	}
	return result, nil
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
