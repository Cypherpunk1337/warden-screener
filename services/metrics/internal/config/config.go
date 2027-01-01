package config

import (
	"fmt"
	"time"

	"github.com/Jagerente/gocfg"
)

type Config struct {
	PprofAddr             string        `env:"PPROF_ADDR,omitempty"`
	DatabaseURL           string        `env:"DATABASE_URL"`
	NatsURL               string        `env:"NATS_URL"`
	SymbolsAPIURL         string        `env:"SYMBOLS_API_URL"`
	CandlesAPIURL         string        `env:"CANDLES_API_URL"`
	Exchange              string        `env:"EXCHANGE"`
	MarketType            string        `env:"MARKET_TYPE"`
	WsURL                 string        `env:"WS_URL,omitempty"`
	SymbolsPerConnection  int           `env:"SYMBOLS_PER_CONNECTION"`
	FlushInterval         time.Duration `env:"FLUSH_INTERVAL"`
	ColdStartBatchSymbols int           `env:"COLD_START_BATCH_SYMBOLS"`
	BaseURL               string        `env:"BASE_URL,omitempty"`
	TickerPollInterval    time.Duration `env:"TICKER_POLL_INTERVAL,omitempty"`

	WindowEnabled         bool          `env:"WINDOW_ENABLED"`
	WindowTradeWsURL      string        `env:"WINDOW_TRADE_WS_URL"`
	WindowIntervals       string        `env:"WINDOW_INTERVALS"`
	WindowPublishInterval time.Duration `env:"WINDOW_PUBLISH_INTERVAL"`
	WindowBatchSize       int           `env:"WINDOW_BATCH_SIZE"`
}

func FromEnv() (Config, error) {
	var config Config
	if err := gocfg.NewDefault().Unmarshal(&config); err != nil {
		return Config{}, err
	}
	if config.ColdStartBatchSymbols < 1 {
		return Config{}, fmt.Errorf("COLD_START_BATCH_SYMBOLS must be positive")
	}
	if config.Exchange == "bitget" || config.Exchange == "kucoin" || config.Exchange == "hyperliquid" {
		if config.BaseURL == "" || config.TickerPollInterval <= 0 {
			return Config{}, fmt.Errorf("BASE_URL and positive TICKER_POLL_INTERVAL are required for %s", config.Exchange)
		}
	} else if config.WsURL == "" {
		return Config{}, fmt.Errorf("WS_URL is required")
	}
	return config, nil
}
