package config

import (
	"github.com/Jagerente/gocfg"
)

type Config struct {
	PprofAddr            string  `env:"PPROF_ADDR,omitempty"`
	DatabaseURL          string  `env:"DATABASE_URL"`
	NatsURL              string  `env:"NATS_URL"`
	SymbolsAPIURL        string  `env:"SYMBOLS_API_URL"`
	Exchange             string  `env:"EXCHANGE"`
	MarketType           string  `env:"MARKET_TYPE"`
	WsURL                string  `env:"WS_URL"`
	SymbolsPerConnection int     `env:"SYMBOLS_PER_CONNECTION"`
	MergeWindowMs        int     `env:"ALGO_MERGE_WINDOW_MS"`
	MergeFlushMs         int     `env:"ALGO_MERGE_FLUSH_MS"`
	SweepIntervalMs      int     `env:"ALGO_SWEEP_INTERVAL_MS"`
	DBFlushMs            int     `env:"ALGO_DB_FLUSH_MS"`
	RetentionHours       int     `env:"ALGO_RETENTION_HOURS"`
	IgnoredBaseAssets    string  `env:"ALGO_IGNORED_BASE_ASSETS,omitempty"`
	VolumeTolerance      float64 `env:"ALGO_P_VOLUME_TOLERANCE"`
	MaxCV                float64 `env:"ALGO_P_MAX_CV"`
	MinPrints            int     `env:"ALGO_P_MIN_PRINTS"`
	MinIntervalSec       float64 `env:"ALGO_P_MIN_INTERVAL_SEC"`
	MaxIntervalSec       float64 `env:"ALGO_P_MAX_INTERVAL_SEC"`
	MinPrintNotional     float64 `env:"ALGO_P_MIN_PRINT_NOTIONAL"`
	FinishFactor         float64 `env:"ALGO_P_FINISH_FACTOR"`
	MaxSkippedTicks      int     `env:"ALGO_P_MAX_SKIPPED_TICKS"`
	StatsWindow          int     `env:"ALGO_P_STATS_WINDOW"`
	MaxPrintsStored      int     `env:"ALGO_P_MAX_PRINTS_STORED"`
	MaxCandidatesPerKey  int     `env:"ALGO_P_MAX_CANDIDATES_PER_KEY"`
	MaxIntervalDeviation float64 `env:"ALGO_P_MAX_INTERVAL_DEVIATION"`
	GapVolumeTolerance   float64 `env:"ALGO_G_VOLUME_TOLERANCE"`
	GapMinPrints         int     `env:"ALGO_G_MIN_PRINTS"`
	GapMinUnitSec        float64 `env:"ALGO_G_MIN_UNIT_SEC"`
	GapMaxUnitSec        float64 `env:"ALGO_G_MAX_UNIT_SEC"`
	GapMaxGapTicks       int     `env:"ALGO_G_MAX_GAP_TICKS"`
	GapMaxGapSec         float64 `env:"ALGO_G_MAX_GAP_SEC"`
	GapMaxResidual       float64 `env:"ALGO_G_MAX_RESIDUAL"`
	GapMinSkipShare      float64 `env:"ALGO_G_MIN_SKIP_SHARE"`
	GapMinStepShare      float64 `env:"ALGO_G_MIN_STEP_SHARE"`
	CalibrationLog       bool    `env:"ALGO_CALIBRATION_LOG,omitempty"`
}

func FromEnv() (Config, error) {
	var config Config
	if err := gocfg.NewDefault().Unmarshal(&config); err != nil {
		return Config{}, err
	}
	return config, nil
}
