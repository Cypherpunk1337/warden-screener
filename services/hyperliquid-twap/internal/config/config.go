package config

import (
	"github.com/Jagerente/gocfg"
)

type Config struct {
	NatsURL                string  `env:"NATS_URL"`
	DatabaseURL            string  `env:"DATABASE_URL"`
	HypurrscanBaseURL      string  `env:"HYPURRSCAN_BASE_URL"`
	HLInfoURL              string  `env:"HL_INFO_URL"`
	HLWsURL                string  `env:"HL_WS_URL"`
	HypurrscanIntervalSec  int     `env:"HYPURRSCAN_INTERVAL_SEC"`
	AssetRefreshSec        int     `env:"ASSET_REFRESH_SEC"`
	MinNotionalUSD         float64 `env:"MIN_NOTIONAL_USD"`
	HTTPRequestTimeoutSec  int     `env:"HTTP_REQUEST_TIMEOUT_SEC"`
	HLProxies              string  `env:"HL_PROXIES,omitempty"`
	HLProxyCooldownSec     int     `env:"HL_PROXY_COOLDOWN_SEC"`
	HLWsReconnectBackoffMs int     `env:"HL_WS_RECONNECT_BACKOFF_MS"`
	RetentionDays          int     `env:"RETENTION_DAYS"`
	RetentionCleanupSec    int     `env:"RETENTION_CLEANUP_INTERVAL_SEC"`
	RetentionBatchSize     int     `env:"RETENTION_BATCH_SIZE"`
}

func FromEnv() (Config, error) {
	var config Config
	if err := gocfg.NewDefault().Unmarshal(&config); err != nil {
		return Config{}, err
	}
	return config, nil
}
