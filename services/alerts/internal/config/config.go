package config

import (
	"time"

	"github.com/Jagerente/gocfg"
)

type WorkerConfig struct {
	DatabaseURL                     string `env:"DATABASE_URL"`
	NatsURL                         string `env:"NATS_URL"`
	TelegramBotToken                string `env:"TELEGRAM_BOT_TOKEN,omitempty"`
	TelegramChatID                  int64  `env:"TELEGRAM_CHAT_ID,omitempty"`
	TelegramSendRetryCount          int    `env:"TELEGRAM_SEND_RETRY_COUNT"`
	TelegramSendRetryBaseMS         int    `env:"TELEGRAM_SEND_RETRY_BASE_MS"`
	SymbolsPerConnection            int    `env:"SYMBOLS_PER_CONNECTION"`
	BinanceFuturesWsURL             string `env:"BINANCE_FUTURES_WS_URL"`
	BybitLinearWsURL                string `env:"BYBIT_LINEAR_WS_URL"`
	OkxSwapWsURL                    string `env:"OKX_SWAP_WS_URL"`
	BinanceSpotWsURL                string `env:"BINANCE_SPOT_WS_URL"`
	BybitSpotWsURL                  string `env:"BYBIT_SPOT_WS_URL"`
	OkxSpotWsURL                    string `env:"OKX_SPOT_WS_URL"`
	GateFuturesWsURL                string `env:"GATE_FUTURES_WS_URL"`
	GateSpotWsURL                   string `env:"GATE_SPOT_WS_URL"`
	AsterFuturesWsURL               string `env:"ASTER_FUTURES_WS_URL"`
	AsterSpotWsURL                  string `env:"ASTER_SPOT_WS_URL"`
	BitgetWsURL                     string `env:"BITGET_WS_URL"`
	BitgetSymbolsPerConnection      int    `env:"BITGET_SYMBOLS_PER_CONNECTION"`
	KucoinSpotWsURL                 string `env:"KUCOIN_SPOT_WS_URL"`
	KucoinFuturesWsURL              string `env:"KUCOIN_FUTURES_WS_URL"`
	KucoinSymbolsPerConnection      int    `env:"KUCOIN_SYMBOLS_PER_CONNECTION"`
	HyperliquidWsURL                string `env:"HYPERLIQUID_WS_URL"`
	HyperliquidSymbolsPerConnection int    `env:"HYPERLIQUID_SYMBOLS_PER_CONNECTION"`

	ChartCandleInterval   string        `env:"CHART_CANDLE_INTERVAL"`
	ChartCandleLimit      int           `env:"CHART_CANDLE_LIMIT"`
	ChartFetchTimeout     time.Duration `env:"CHART_FETCH_TIMEOUT"`
	ChartCacheTTL         time.Duration `env:"CHART_CACHE_TTL"`
	ChartErrorCooldown    time.Duration `env:"CHART_ERROR_COOLDOWN"`
	ChartMaxConcurrency   int           `env:"CHART_MAX_CONCURRENCY"`
	BinanceFuturesRestURL string        `env:"BINANCE_FUTURES_REST_URL"`
	BinanceSpotRestURL    string        `env:"BINANCE_SPOT_REST_URL"`
	BybitRestURL          string        `env:"BYBIT_REST_URL"`
	OkxRestURL            string        `env:"OKX_REST_URL"`
	GateRestURL           string        `env:"GATE_REST_URL"`
	AsterFuturesRestURL   string        `env:"ASTER_FUTURES_REST_URL"`
	AsterSpotRestURL      string        `env:"ASTER_SPOT_REST_URL"`
	BitgetRestURL         string        `env:"BITGET_REST_URL"`
	KucoinSpotRestURL     string        `env:"KUCOIN_SPOT_REST_URL"`
	KucoinFuturesRestURL  string        `env:"KUCOIN_FUTURES_REST_URL"`
	HyperliquidRestURL    string        `env:"HYPERLIQUID_REST_URL"`

	CustomAlertWindows        string  `env:"CUSTOM_ALERT_WINDOWS"`
	WindowDemandSeconds       float64 `env:"WINDOW_DEMAND_SECONDS"`
	CustomAlertConditionsMax  int     `env:"CUSTOM_ALERT_CONDITIONS_MAX"`
	CustomAlertNameMaxLen     int     `env:"CUSTOM_ALERT_NAME_MAX_LEN"`
	CustomAlertSymbolsMax     int     `env:"CUSTOM_ALERT_SYMBOLS_MAX"`
	CustomAlertCooldownMinSec int     `env:"CUSTOM_ALERT_COOLDOWN_MIN_SEC"`
	CustomAlertMaxPerHour     int     `env:"CUSTOM_ALERT_MAX_PER_HOUR"`

	SettingsInternalURL    string        `env:"SETTINGS_INTERNAL_URL"`
	SettingsRequestTimeout time.Duration `env:"SETTINGS_REQUEST_TIMEOUT"`
	SettingsRetryInterval  time.Duration `env:"SETTINGS_RETRY_INTERVAL"`
	SettingsResyncInterval time.Duration `env:"SETTINGS_RESYNC_INTERVAL"`
	SettingsPageLimit      int           `env:"SETTINGS_PAGE_LIMIT"`
}

type APIConfig struct {
	DatabaseURL             string `env:"DATABASE_URL"`
	NatsURL                 string `env:"NATS_URL"`
	TelegramBotToken        string `env:"TELEGRAM_BOT_TOKEN,omitempty"`
	TelegramChatID          int64  `env:"TELEGRAM_CHAT_ID,omitempty"`
	TelegramSendRetryCount  int    `env:"TELEGRAM_SEND_RETRY_COUNT"`
	TelegramSendRetryBaseMS int    `env:"TELEGRAM_SEND_RETRY_BASE_MS"`
	ListLimitMax            int    `env:"LIST_LIMIT_MAX"`

	CustomAlertWindows        string `env:"CUSTOM_ALERT_WINDOWS"`
	CustomAlertConditionsMax  int    `env:"CUSTOM_ALERT_CONDITIONS_MAX"`
	CustomAlertNameMaxLen     int    `env:"CUSTOM_ALERT_NAME_MAX_LEN"`
	CustomAlertSymbolsMax     int    `env:"CUSTOM_ALERT_SYMBOLS_MAX"`
	CustomAlertCooldownMinSec int    `env:"CUSTOM_ALERT_COOLDOWN_MIN_SEC"`
	CustomAlertMaxPerHour     int    `env:"CUSTOM_ALERT_MAX_PER_HOUR"`
}

func WorkerFromEnv() (WorkerConfig, error) {
	var c WorkerConfig
	if err := gocfg.NewDefault().Unmarshal(&c); err != nil {
		return WorkerConfig{}, err
	}
	return c, nil
}

func APIFromEnv() (APIConfig, error) {
	var c APIConfig
	if err := gocfg.NewDefault().Unmarshal(&c); err != nil {
		return APIConfig{}, err
	}
	return c, nil
}
