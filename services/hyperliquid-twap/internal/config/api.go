package config

import (
	"github.com/Jagerente/gocfg"
)

type APIConfig struct {
	DatabaseURL           string `env:"DATABASE_URL"`
	HLInfoURL             string `env:"HL_INFO_URL"`
	HLProxies             string `env:"HL_PROXIES,omitempty"`
	HLProxyCooldownSec    int    `env:"HL_PROXY_COOLDOWN_SEC"`
	HTTPRequestTimeoutSec int    `env:"HTTP_REQUEST_TIMEOUT_SEC"`
	PositionsCacheTTLSec  int    `env:"POSITIONS_CACHE_TTL_SEC"`
}

func APIFromEnv() (APIConfig, error) {
	var c APIConfig
	if err := gocfg.NewDefault().Unmarshal(&c); err != nil {
		return APIConfig{}, err
	}
	return c, nil
}
