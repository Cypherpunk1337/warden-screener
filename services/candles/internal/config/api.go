package config

import (
	"github.com/Jagerente/gocfg"
)

type APIConfig struct {
	DatabaseURL                    string  `env:"DATABASE_URL"`
	BinanceRequestIntervalMs       int     `env:"BINANCE_REQUEST_INTERVAL_MS"`
	BinanceMaxWaitMs               int     `env:"BINANCE_MAX_WAIT_MS"`
	BinanceProxies                 string  `env:"BINANCE_PROXIES,omitempty"`
	BinanceHTTPTimeoutSec          int     `env:"BINANCE_HTTP_TIMEOUT_SEC"`
	BinanceAggTradesURL            string  `env:"BINANCE_AGGTRADES_URL"`
	BinancePingURL                 string  `env:"BINANCE_PING_URL"`
	BinanceKeepAliveIntervalSec    int     `env:"BINANCE_KEEPALIVE_INTERVAL_SEC"`
	BinanceHedgeAfterMs            int     `env:"BINANCE_HEDGE_AFTER_MS"`
	RedisURL                       string  `env:"REDIS_URL"`
	CacheFreshTTLSec               int     `env:"BINANCE_CACHE_FRESH_TTL_SEC"`
	CacheImmutableTTLSec           int     `env:"BINANCE_CACHE_IMMUTABLE_TTL_SEC"`
	CacheFreshThresholdMs          int64   `env:"BINANCE_CACHE_FRESH_THRESHOLD_MS"`
	BinanceWeightLimitPerMin       int     `env:"BINANCE_WEIGHT_LIMIT_PER_MIN"`
	BinanceWeightSafetyRatio       float64 `env:"BINANCE_WEIGHT_SAFETY_RATIO"`
	BinanceSoftCooldownSec         int     `env:"BINANCE_SOFT_COOLDOWN_SEC"`
	BinanceHardCooldownSec         int     `env:"BINANCE_HARD_COOLDOWN_SEC"`
	BinanceSlowProxyCooldownSec    int     `env:"BINANCE_SLOW_PROXY_COOLDOWN_SEC"`
	BinanceMaxRetriesPerRequest    int     `env:"BINANCE_MAX_RETRIES_PER_REQUEST"`
	BinanceMaxWindowMs             int64   `env:"BINANCE_MAX_WINDOW_MS"`
	BinanceSubwindowMs             int64   `env:"BINANCE_SUBWINDOW_MS"`
	BinanceMaxParallel             int     `env:"BINANCE_MAX_PARALLEL"`
	BinanceMaxRequestsPerSubwindow int     `env:"BINANCE_MAX_REQUESTS_PER_SUBWINDOW"`
	KucoinSpotBaseURL              string  `env:"KUCOIN_SPOT_BASE_URL"`
	KucoinFuturesBaseURL           string  `env:"KUCOIN_FUTURES_BASE_URL"`
	KucoinHTTPTimeoutSec           int     `env:"KUCOIN_HTTP_TIMEOUT_SEC"`
}

func APIFromEnv() (APIConfig, error) {
	var c APIConfig
	if err := gocfg.NewDefault().Unmarshal(&c); err != nil {
		return APIConfig{}, err
	}
	return c, nil
}
