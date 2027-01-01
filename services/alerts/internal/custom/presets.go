package custom

var Markets = []MarketSpec{
	{Market: "binance:futures", Label: "Binance Futures"},
	{Market: "bybit:linear", Label: "Bybit Linear"},
	{Market: "okx:swap", Label: "OKX Swap"},
	{Market: "binance:spot", Label: "Binance Spot"},
	{Market: "bybit:spot", Label: "Bybit Spot"},
	{Market: "okx:spot", Label: "OKX Spot"},
	{Market: "gate:futures", Label: "Gate Futures"},
	{Market: "gate:spot", Label: "Gate Spot"},
	{Market: "aster:futures", Label: "Aster Futures"},
	{Market: "aster:spot", Label: "Aster Spot"},
	{Market: "bitget:futures", Label: "Bitget Futures"},
	{Market: "bitget:spot", Label: "Bitget Spot"},
	{Market: "kucoin:futures", Label: "KuCoin Futures"},
	{Market: "kucoin:spot", Label: "KuCoin Spot"},
	{Market: "hyperliquid:futures", Label: "Hyperliquid Futures"},
}

type PresetCondition struct {
	Metric string  `json:"metric"`
	Window string  `json:"window"`
	Op     string  `json:"op"`
	Value  float64 `json:"value"`
}

type Preset struct {
	Key             string            `json:"key"`
	Name            string            `json:"name"`
	Description     string            `json:"description"`
	Logic           string            `json:"logic"`
	Conditions      []PresetCondition `json:"conditions"`
	MinVolume24hUSD float64           `json:"min_volume24h_usd"`
	CooldownSec     int               `json:"cooldown_sec"`
}

var Presets = []Preset{
	{
		Key:         "volume_spike",
		Name:        "Всплеск объёма",
		Description: "Объём за минуту впятеро выше обычного для этой монеты",
		Logic:       LogicAll,
		Conditions: []PresetCondition{
			{Metric: MetricVolumeUSD, Window: "1m", Op: OpRatioGreater, Value: 5},
		},
		MinVolume24hUSD: 10_000_000,
		CooldownSec:     300,
	},
	{
		Key:         "volume_spike_fast",
		Name:        "Резкий всплеск за 15 секунд",
		Description: "Объём за 15 секунд втрое выше обычного",
		Logic:       LogicAll,
		Conditions: []PresetCondition{
			{Metric: MetricVolumeUSD, Window: "15s", Op: OpRatioGreater, Value: 3},
		},
		MinVolume24hUSD: 20_000_000,
		CooldownSec:     180,
	},
	{
		Key:         "buy_pressure",
		Name:        "Агрессивные покупки",
		Description: "Дельта за минуту выше полумиллиона долларов и цена растёт",
		Logic:       LogicAll,
		Conditions: []PresetCondition{
			{Metric: MetricDeltaUSD, Window: "1m", Op: OpRiseGreater, Value: 500_000},
			{Metric: MetricPriceChangePct, Window: "1m", Op: OpRiseGreater, Value: 0.3},
		},
		MinVolume24hUSD: 10_000_000,
		CooldownSec:     300,
	},
	{
		Key:         "sell_pressure",
		Name:        "Агрессивные продажи",
		Description: "Дельта за минуту падает больше чем на полмиллиона и цена снижается",
		Logic:       LogicAll,
		Conditions: []PresetCondition{
			{Metric: MetricDeltaUSD, Window: "1m", Op: OpFallGreater, Value: 500_000},
			{Metric: MetricPriceChangePct, Window: "1m", Op: OpFallGreater, Value: 0.3},
		},
		MinVolume24hUSD: 10_000_000,
		CooldownSec:     300,
	},
	{
		Key:         "trade_burst",
		Name:        "Много сделок",
		Description: "Больше тысячи сделок за минуту",
		Logic:       LogicAll,
		Conditions: []PresetCondition{
			{Metric: MetricTradeCount, Window: "1m", Op: OpGreater, Value: 1000},
		},
		MinVolume24hUSD: 5_000_000,
		CooldownSec:     600,
	},
	{
		Key:         "whale_trade",
		Name:        "Крупная сделка",
		Description: "Одна сделка дороже ста тысяч долларов",
		Logic:       LogicAll,
		Conditions: []PresetCondition{
			{Metric: MetricMaxTradeUSD, Window: "1m", Op: OpGreater, Value: 100_000},
		},
		MinVolume24hUSD: 5_000_000,
		CooldownSec:     300,
	},
	{
		Key:         "volume_hour",
		Name:        "Час аномального объёма",
		Description: "За час наторговали больше чем в два с половиной раза от обычного — интерес держится, а не мелькнул",
		Logic:       LogicAll,
		Conditions: []PresetCondition{
			{Metric: MetricVolumeUSD, Window: "1h", Op: OpRatioGreater, Value: 2.5},
		},
		MinVolume24hUSD: 10_000_000,
		CooldownSec:     900,
	},
	{
		Key:         "spike_on_calm",
		Name:        "Всплеск на спокойной монете",
		Description: "Объём подскочил вшестеро у монеты, которая обычно ходит тихо — такое движение заметнее",
		Logic:       LogicAll,
		Conditions: []PresetCondition{
			{Metric: MetricVolumeUSD, Window: "1m", Op: OpRatioGreater, Value: 6},
			{Metric: MetricNATR1m30, Window: "1m", Op: OpLess, Value: 0.3},
		},
		MinVolume24hUSD: 10_000_000,
		CooldownSec:     600,
	},
	{
		Key:         "against_market",
		Name:        "Движение против рынка",
		Description: "Всплеск объёма у монеты, которая почти не ходит за биткоином — своя история, а не общий рыночный сдвиг",
		Logic:       LogicAll,
		Conditions: []PresetCondition{
			{Metric: MetricVolumeUSD, Window: "1m", Op: OpRatioGreater, Value: 4},
			{Metric: MetricCorrelation, Window: "1m", Op: OpLess, Value: 0.1},
		},
		MinVolume24hUSD: 10_000_000,
		CooldownSec:     600,
	},
	{
		Key:         "price_jump",
		Name:        "Резкий рывок цены",
		Description: "Цена ушла больше чем на полтора процента за минуту в любую сторону",
		Logic:       LogicAll,
		Conditions: []PresetCondition{
			{Metric: MetricPriceChangePct, Window: "1m", Op: OpMoveGreater, Value: 1.5},
		},
		MinVolume24hUSD: 10_000_000,
		CooldownSec:     300,
	},
	{
		Key:         "daily_gainer",
		Name:        "Рост за сутки",
		Description: "Монета прибавила больше десяти процентов за двадцать четыре часа",
		Logic:       LogicAll,
		Conditions: []PresetCondition{
			{Metric: MetricPriceChangePct, Window: "24h", Op: OpRiseGreater, Value: 10},
		},
		MinVolume24hUSD: 20_000_000,
		CooldownSec:     3600,
	},
	{
		Key:         "daily_loser",
		Name:        "Обвал за сутки",
		Description: "Монета потеряла больше десяти процентов за двадцать четыре часа",
		Logic:       LogicAll,
		Conditions: []PresetCondition{
			{Metric: MetricPriceChangePct, Window: "24h", Op: OpFallGreater, Value: 10},
		},
		MinVolume24hUSD: 20_000_000,
		CooldownSec:     3600,
	},
	{
		Key:         "funding_extreme",
		Name:        "Перегретый фандинг",
		Description: "Ставка финансирования по модулю выше 0.05% — рынок сильно перекошен в одну сторону",
		Logic:       LogicAll,
		Conditions: []PresetCondition{
			{Metric: MetricFundingRate, Window: "1m", Op: OpMoveGreater, Value: 0.05},
		},
		MinVolume24hUSD: 20_000_000,
		CooldownSec:     3600,
	},
	{
		Key:         "whale_in_quiet",
		Name:        "Крупный игрок в тихой монете",
		Description: "Одна сделка размером с целую обычную минуту этой монеты — заходит кто-то крупный",
		Logic:       LogicAll,
		Conditions: []PresetCondition{
			{Metric: MetricMaxTradeUSD, Window: "1m", Op: OpGreater, Value: 50_000},
			{Metric: MetricAvgVolumeUSD, Window: "1h", Op: OpLess, Value: 50_000},
		},
		MinVolume24hUSD: 5_000_000,
		CooldownSec:     600,
	},
	{
		Key:         "range_burst",
		Name:        "Размах без направления",
		Description: "За пять минут цену размотало больше чем на два процента — активная торговля в обе стороны",
		Logic:       LogicAll,
		Conditions: []PresetCondition{
			{Metric: MetricRangePct, Window: "5m", Op: OpGreater, Value: 2},
		},
		MinVolume24hUSD: 10_000_000,
		CooldownSec:     600,
	},
}
