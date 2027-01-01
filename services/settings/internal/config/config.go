package config

import (
	"time"

	"github.com/Jagerente/gocfg"
)

type Config struct {
	DatabaseURL         string        `env:"DATABASE_URL"`
	NatsURL             string        `env:"NATS_URL"`
	HTTPAddr            string        `env:"HTTP_ADDR"`
	HTTPReadTimeout     time.Duration `env:"HTTP_READ_TIMEOUT"`
	HTTPWriteTimeout    time.Duration `env:"HTTP_WRITE_TIMEOUT"`
	HTTPIdleTimeout     time.Duration `env:"HTTP_IDLE_TIMEOUT"`
	ShutdownTimeout     time.Duration `env:"SHUTDOWN_TIMEOUT"`
	RequestBodyMaxBytes int64         `env:"REQUEST_BODY_MAX_BYTES"`

	DocMaxBytes        int           `env:"SETTINGS_DOC_MAX_BYTES"`
	DrawingMaxBytes    int           `env:"SETTINGS_DRAWING_MAX_BYTES"`
	DrawingsMaxPerUser int           `env:"SETTINGS_DRAWINGS_MAX_PER_USER"`
	WriteRatePerMinute int           `env:"SETTINGS_WRITE_RATE_PER_MINUTE"`
	WriteBurst         int           `env:"SETTINGS_WRITE_BURST"`
	RateLimiterTTL     time.Duration `env:"SETTINGS_RATE_LIMITER_TTL"`
	HistoryInterval    time.Duration `env:"SETTINGS_HISTORY_INTERVAL"`
	HistoryLimit       int           `env:"SETTINGS_HISTORY_LIMIT"`
	InternalPageLimit  int           `env:"SETTINGS_INTERNAL_PAGE_LIMIT"`
}

func FromEnv() (Config, error) {
	var config Config
	if err := gocfg.NewDefault().Unmarshal(&config); err != nil {
		return Config{}, err
	}
	return config, nil
}
