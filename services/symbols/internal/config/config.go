package config

import (
	"time"

	"github.com/Jagerente/gocfg"
)

type Config struct {
	DatabaseURL  string        `env:"DATABASE_URL"`
	NatsURL      string        `env:"NATS_URL"`
	PollInterval time.Duration `env:"POLL_INTERVAL"`

	BinanceSpotBaseURL    string `env:"BINANCE_SPOT_BASE_URL"`
	BinanceFuturesBaseURL string `env:"BINANCE_FUTURES_BASE_URL"`
	BybitSpotBaseURL      string `env:"BYBIT_SPOT_BASE_URL"`
	BybitLinearBaseURL    string `env:"BYBIT_LINEAR_BASE_URL"`
	BitgetSpotBaseURL     string `env:"BITGET_SPOT_BASE_URL"`
	BitgetFuturesBaseURL  string `env:"BITGET_FUTURES_BASE_URL"`
	GateSpotBaseURL       string `env:"GATE_SPOT_BASE_URL"`
	GateFuturesBaseURL    string `env:"GATE_FUTURES_BASE_URL"`
	AsterSpotBaseURL      string `env:"ASTER_SPOT_BASE_URL"`
	AsterFuturesBaseURL   string `env:"ASTER_FUTURES_BASE_URL"`
	KucoinSpotBaseURL     string `env:"KUCOIN_SPOT_BASE_URL"`
	KucoinFuturesBaseURL  string `env:"KUCOIN_FUTURES_BASE_URL"`
	HyperliquidBaseURL    string `env:"HYPERLIQUID_BASE_URL"`
	OkxSpotBaseURL        string `env:"OKX_SPOT_BASE_URL"`
	OkxSwapBaseURL        string `env:"OKX_SWAP_BASE_URL"`
}

func FromEnv() (Config, error) {
	var config Config
	if err := gocfg.NewDefault().Unmarshal(&config); err != nil {
		return Config{}, err
	}
	return config, nil
}
