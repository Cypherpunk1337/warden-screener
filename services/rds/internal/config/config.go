package config

import "github.com/Jagerente/gocfg"

type Config struct {
	NatsURL  string `env:"NATS_URL"`
	LogLevel string `env:"LOG_LEVEL,omitempty"`
}

func FromEnv() (Config, error) {
	var config Config
	if err := gocfg.NewDefault().Unmarshal(&config); err != nil {
		return Config{}, err
	}
	return config, nil
}
