package config

import (
	"strconv"
	"strings"

	"github.com/Jagerente/gocfg"
)

type Config struct {
	DatabaseURL                string  `env:"DATABASE_URL"`
	NatsURL                    string  `env:"NATS_URL"`
	SymbolsAPIURL              string  `env:"SYMBOLS_API_URL"`
	Exchange                   string  `env:"EXCHANGE"`
	MarketType                 string  `env:"MARKET_TYPE"`
	BaseURL                    string  `env:"BASE_URL"`
	WsURL                      string  `env:"WS_URL"`
	TradesWsURL                string  `env:"TRADES_WS_URL,omitempty"`
	ContinuitySeconds          float64 `env:"CONTINUITY_SECONDS"`
	DensityMinNotional         float64 `env:"DENSITY_MIN_NOTIONAL"`
	MinDensityVolume           float64 `env:"MIN_DENSITY_VOLUME"`
	SymbolsMinVolume           string  `env:"SYMBOLS_MIN_VOLUME,omitempty"`
	DensitySmallRatio          float64 `env:"DENSITY_SMALL_RATIO"`
	DensityMediumRatio         float64 `env:"DENSITY_MEDIUM_RATIO"`
	DensityLargeRatio          float64 `env:"DENSITY_LARGE_RATIO"`
	DensityExitFactor          float64 `env:"DENSITY_EXIT_FACTOR"`
	DensityUpdateMinChangePct  float64 `env:"DENSITY_UPDATE_MIN_CHANGE_PERCENT"`
	DensityAvgRangePercent     float64 `env:"DENSITY_AVG_RANGE_PERCENT"`
	DensityDustFraction        float64 `env:"DENSITY_DUST_FRACTION"`
	DensityBaselineIntervalSec float64 `env:"DENSITY_BASELINE_INTERVAL_SECONDS"`
	DensityClusterLevelRatio   float64 `env:"DENSITY_CLUSTER_LEVEL_RATIO"`
	DensityClusterMaxGapBps    float64 `env:"DENSITY_CLUSTER_MAX_GAP_BPS"`
	DensityClusterMaxGapTicks  float64 `env:"DENSITY_CLUSTER_MAX_GAP_TICKS"`
	DensityClusterMinLevels    int     `env:"DENSITY_CLUSTER_MIN_LEVELS"`
	DensityClusterMaxShare     float64 `env:"DENSITY_CLUSTER_MAX_SHARE"`
	DensityClusterMaxDistance  float64 `env:"DENSITY_CLUSTER_MAX_DISTANCE_PERCENT"`
	DensityMaxDistance         float64 `env:"DENSITY_MAX_DISTANCE_PERCENT"`
	DensityDistanceUpdateStep  float64 `env:"DENSITY_DISTANCE_UPDATE_STEP_PERCENT"`
	DensityClusterIntervalSec  float64 `env:"DENSITY_CLUSTER_INTERVAL_SECONDS"`
	IgnoredBaseAssets          string  `env:"IGNORED_BASE_ASSETS,omitempty"`
	DepthLimit                 int     `env:"DEPTH_LIMIT"`
	SymbolsPerConnection       int     `env:"SYMBOLS_PER_CONNECTION"`
	ApproachEnterPercent       float64 `env:"APPROACH_ENTER_PERCENT,omitempty"`
	ApproachRearmPercent       float64 `env:"APPROACH_REARM_PERCENT,omitempty"`
	ErosionEatenFraction       float64 `env:"EROSION_EATEN_FRACTION,omitempty"`
	ErosionWindowSeconds       float64 `env:"EROSION_WINDOW_SECONDS,omitempty"`
	PprofAddr                  string  `env:"PPROF_ADDR,omitempty"`
	BookBufferLimit            int     `env:"BOOK_BUFFER_LIMIT"`
	SnapshotRetrySeconds       float64 `env:"SNAPSHOT_RETRY_SECONDS"`
	SnapshotIntervalMs         int     `env:"SNAPSHOT_INTERVAL_MS"`
	DensityFlushSeconds        float64 `env:"DENSITY_FLUSH_SECONDS"`
}

func FromEnv() (Config, error) {
	var config Config
	if err := gocfg.NewDefault().Unmarshal(&config); err != nil {
		return Config{}, err
	}
	return config, nil
}

func ParseSymbolsMins(raw string) map[string]float64 {
	result := make(map[string]float64)
	for _, pair := range strings.Split(raw, ",") {
		asset, value, ok := strings.Cut(strings.TrimSpace(pair), ":")
		if !ok {
			continue
		}
		parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil || parsed <= 0 {
			continue
		}
		result[strings.ToUpper(strings.TrimSpace(asset))] = parsed
	}
	return result
}
