package config

import (
	"github.com/Jagerente/gocfg"
)

type Config struct {
	PprofAddr              string  `env:"PPROF_ADDR,omitempty"`
	DatabaseURL            string  `env:"DATABASE_URL"`
	NatsURL                string  `env:"NATS_URL"`
	SymbolsAPIURL          string  `env:"SYMBOLS_API_URL"`
	Exchange               string  `env:"EXCHANGE"`
	MarketType             string  `env:"MARKET_TYPE"`
	WsURL                  string  `env:"WS_URL"`
	SymbolsPerConnection   int     `env:"SYMBOLS_PER_CONNECTION"`
	Threshold1s            float64 `env:"THRESHOLD_1S"`
	Threshold1m            float64 `env:"THRESHOLD_1M"`
	Threshold5m            float64 `env:"THRESHOLD_5M"`
	BigTradeWindowMs       int     `env:"BIG_TRADE_WINDOW_MS"`
	BigTradeFlushMs        int     `env:"BIG_TRADE_FLUSH_MS"`
	BigTradeMinNotionalUsd float64 `env:"BIG_TRADE_MIN_NOTIONAL_USD"`
	BigTradeIgnoredAssets  string  `env:"BIG_TRADE_IGNORED_ASSETS,omitempty"`
	BigTradeRetentionDays  int     `env:"BIG_TRADE_RETENTION_DAYS"`
	ImpulseRetentionDays   int     `env:"IMPULSE_RETENTION_DAYS"`
}

func FromEnv() (Config, error) {
	var config Config
	if err := gocfg.NewDefault().Unmarshal(&config); err != nil {
		return Config{}, err
	}
	return config, nil
}
