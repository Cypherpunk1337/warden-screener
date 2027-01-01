package config

import (
	"github.com/Jagerente/gocfg"
)

type Config struct {
	NatsURL              string  `env:"NATS_URL"`
	SymbolsAPIURL        string  `env:"SYMBOLS_API_URL"`
	Exchange             string  `env:"EXCHANGE"`
	MarketType           string  `env:"MARKET_TYPE"`
	WsURL                string  `env:"WS_URL"`
	SymbolsPerConnection int     `env:"SYMBOLS_PER_CONNECTION"`
	PinToleranceTicks    float64 `env:"PIN_TOLERANCE_TICKS"`
	PinBeyondTicks       float64 `env:"PIN_BEYOND_TICKS"`
	PinHoldMS            int     `env:"PIN_HOLD_MS"`
	ReleaseRetreatTicks  float64 `env:"RELEASE_RETREAT_TICKS"`
	WallGoneImb          float64 `env:"WALL_GONE_IMB"`
	WallGoneMinPeakImb   float64 `env:"WALL_GONE_MIN_PEAK_IMB"`
	WallGoneHoldMS       int     `env:"WALL_GONE_HOLD_MS"`
}

func FromEnv() (Config, error) {
	var config Config
	if err := gocfg.NewDefault().Unmarshal(&config); err != nil {
		return Config{}, err
	}
	return config, nil
}
