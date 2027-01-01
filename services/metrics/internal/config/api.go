package config

import (
	"github.com/Jagerente/gocfg"
)

type APIConfig struct {
	DatabaseURL string `env:"DATABASE_URL"`
}

func APIFromEnv() (APIConfig, error) {
	var c APIConfig
	if err := gocfg.NewDefault().Unmarshal(&c); err != nil {
		return APIConfig{}, err
	}
	return c, nil
}
