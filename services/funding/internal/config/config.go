package config

import (
	"fmt"

	"github.com/Jagerente/gocfg"
)

type Config struct {
	NatsURL              string `env:"NATS_URL"`
	SymbolsAPIURL        string `env:"SYMBOLS_API_URL"`
	Exchange             string `env:"EXCHANGE"`
	MarketType           string `env:"MARKET_TYPE"`
	WsURL                string `env:"WS_URL,omitempty"`
	SymbolsPerConnection int    `env:"SYMBOLS_PER_CONNECTION,omitempty"`
	PublishIntervalSec   int    `env:"PUBLISH_INTERVAL_SEC"`
	BaseURL              string `env:"BASE_URL,omitempty"`
	PollIntervalSec      int    `env:"POLL_INTERVAL_SEC,omitempty"`
}

func FromEnv() (Config, error) {
	var config Config
	if err := gocfg.NewDefault().Unmarshal(&config); err != nil {
		return Config{}, err
	}
	if config.Exchange == "bitget" || config.Exchange == "hyperliquid" {
		if config.BaseURL == "" || config.PollIntervalSec <= 0 {
			return Config{}, fmt.Errorf("BASE_URL and positive POLL_INTERVAL_SEC are required for %s", config.Exchange)
		}
	} else if config.Exchange == "kucoin" {
		if config.WsURL == "" {
			return Config{}, fmt.Errorf("WS_URL is required for kucoin")
		}
	} else if config.WsURL == "" || config.SymbolsPerConnection <= 0 {
		return Config{}, fmt.Errorf("WS_URL and positive SYMBOLS_PER_CONNECTION are required")
	}
	return config, nil
}
