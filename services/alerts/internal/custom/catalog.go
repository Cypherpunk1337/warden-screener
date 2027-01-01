package custom

const (
	MetricVolumeUSD      = "volume_usd"
	MetricBuyVolumeUSD   = "buy_volume_usd"
	MetricSellVolumeUSD  = "sell_volume_usd"
	MetricDeltaUSD       = "delta_usd"
	MetricTradeCount     = "trade_count"
	MetricMaxTradeUSD    = "max_trade_usd"
	MetricPriceChangePct = "price_change_pct"
	MetricRangePct       = "range_pct"
	MetricAvgVolumeUSD   = "avg_volume_usd"
	MetricNATR1m30       = "natr_1m_30"
	MetricNATR5m14       = "natr_5m_14"
	MetricCorrelation    = "correlation"
	MetricFundingRate    = "funding_rate"
)

var symbolLevelMetrics = map[string]struct{}{
	MetricNATR1m30:    {},
	MetricNATR5m14:    {},
	MetricCorrelation: {},
	MetricFundingRate: {},
}

func IsSymbolLevel(metric string) bool {
	_, ok := symbolLevelMetrics[metric]
	return ok
}

var tradeDerivedMetrics = map[string]struct{}{
	MetricBuyVolumeUSD:  {},
	MetricSellVolumeUSD: {},
	MetricDeltaUSD:      {},
	MetricTradeCount:    {},
}

func TradeDerived(metric string) bool {
	_, ok := tradeDerivedMetrics[metric]
	return ok
}

const (
	OpGreater      = "gt"
	OpLess         = "lt"
	OpRatioGreater = "ratio_gt"
	OpRiseGreater  = "rise_gt"
	OpFallGreater  = "fall_gt"
	OpMoveGreater  = "move_gt"
)

const (
	LogicAll = "all"
	LogicAny = "any"
)

const (
	DirectionAny  = "any"
	DirectionUp   = "up"
	DirectionDown = "down"
)

type DirectionSpec struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

var Directions = []DirectionSpec{
	{Key: DirectionAny, Label: "любое"},
	{Key: DirectionUp, Label: "рост"},
	{Key: DirectionDown, Label: "падение"},
}

func ValidDirection(direction string) bool {
	if direction == "" {
		return true
	}
	for _, spec := range Directions {
		if spec.Key == direction {
			return true
		}
	}
	return false
}

func DirectionApplies(metric string) bool {
	if IsSymbolLevel(metric) {
		return false
	}
	return metric != MetricPriceChangePct
}

func SymbolLevelMetricNames() []string {
	out := make([]string, 0, len(Metrics))
	for _, spec := range Metrics {
		if IsSymbolLevel(spec.Metric) {
			out = append(out, spec.Metric)
		}
	}
	return out
}

func DirectionMetricNames() []string {
	out := make([]string, 0, len(Metrics))
	for _, spec := range Metrics {
		if DirectionApplies(spec.Metric) {
			out = append(out, spec.Metric)
		}
	}
	return out
}

type MetricSpec struct {
	Metric      string   `json:"metric"`
	Label       string   `json:"label"`
	ShortLabel  string   `json:"short_label"`
	Description string   `json:"description"`
	Unit        string   `json:"unit"`
	ValueSuffix string   `json:"value_suffix"`
	MinValue    *float64 `json:"min_value,omitempty"`
	MaxValue    *float64 `json:"max_value,omitempty"`
	Ops         []string `json:"ops"`

	OpLabels       map[string]string `json:"op_labels,omitempty"`
	OpDescriptions map[string]string `json:"op_descriptions,omitempty"`
}

func floatPtr(v float64) *float64 { return &v }

func MetricByName(metric string) (MetricSpec, bool) {
	for _, spec := range Metrics {
		if spec.Metric == metric {
			return spec, true
		}
	}
	return MetricSpec{}, false
}

type WindowSpec struct {
	Window        string `json:"window"`
	Label         string `json:"label"`
	Seconds       int    `json:"seconds"`
	SupportsRatio bool   `json:"supports_ratio"`
}

type MarketSpec struct {
	Market string `json:"market"`
	Label  string `json:"label"`
}

var Metrics = []MetricSpec{
	{
		Metric:      MetricVolumeUSD,
		Label:       "Объём",
		ShortLabel:  "Объём",
		Description: "Сколько долларов наторговали по монете за выбранный отрезок времени.",
		Unit:        "usd",
		ValueSuffix: "$",
		Ops:         []string{OpRatioGreater, OpGreater, OpLess},
	},
	{
		Metric:      MetricBuyVolumeUSD,
		Label:       "Объём покупок",
		ShortLabel:  "Покупки",
		Description: "Часть объёма, где покупатель забирал по цене продавца. На длинных отрезках доступно только после того, как сервис накопит столько живых данных.",
		Unit:        "usd",
		ValueSuffix: "$",
		Ops:         []string{OpGreater},
	},
	{
		Metric:      MetricSellVolumeUSD,
		Label:       "Объём продаж",
		ShortLabel:  "Продажи",
		Description: "Часть объёма, где продавец отдавал по цене покупателя. На длинных отрезках доступно только после того, как сервис накопит столько живых данных.",
		Unit:        "usd",
		ValueSuffix: "$",
		Ops:         []string{OpGreater},
	},
	{
		Metric:      MetricDeltaUSD,
		Label:       "Дельта",
		ShortLabel:  "Дельта",
		Description: "Перевес одной стороны: покупки минус продажи. Плюс — давят покупатели, минус — продавцы. На длинных отрезках доступно только после того, как сервис накопит столько живых данных.",
		Unit:        "usd",
		ValueSuffix: "$",
		Ops:         []string{OpRiseGreater, OpFallGreater, OpMoveGreater},
	},
	{
		Metric:      MetricTradeCount,
		Label:       "Количество сделок",
		ShortLabel:  "Сделок",
		Description: "Сколько сделок прошло за отрезок. Растёт, когда в монету заходит толпа, даже на малых объёмах. На длинных отрезках доступно только после того, как сервис накопит столько живых данных.",
		Unit:        "count",
		ValueSuffix: "сделок",
		Ops:         []string{OpRatioGreater, OpGreater},
	},
	{
		Metric:      MetricMaxTradeUSD,
		Label:       "Крупнейшая сделка",
		ShortLabel:  "Крупнейшая",
		Description: "Самая большая одиночная сделка за отрезок. Помогает ловить заход крупного участника. Считается только по живым сделкам, поэтому на длинных отрезках доступна после накопления данных.",
		Unit:        "usd",
		ValueSuffix: "$",
		Ops:         []string{OpGreater},
	},
	{
		Metric:      MetricPriceChangePct,
		Label:       "Изменение цены",
		ShortLabel:  "Цена",
		Description: "На сколько процентов ушла цена от начала отрезка к его концу.",
		Unit:        "percent",
		ValueSuffix: "%",
		Ops:         []string{OpRiseGreater, OpFallGreater, OpMoveGreater},
	},
	{
		Metric:      MetricRangePct,
		Label:       "Диапазон цены",
		ShortLabel:  "Диапазон",
		Description: "Размах между максимумом и минимумом за отрезок. Ловит пилу, когда итоговое изменение близко к нулю.",
		Unit:        "percent",
		ValueSuffix: "%",
		Ops:         []string{OpGreater},
	},
	{
		Metric:      MetricAvgVolumeUSD,
		Label:       "Средний объём минуты",
		ShortLabel:  "Ср. объём",
		Description: "Средний объём одной минуты внутри отрезка. Для окна в час это объём за час, делённый на шестьдесят. Удобно как фильтр ликвидности.",
		Unit:        "usd",
		ValueSuffix: "$",
		Ops:         []string{OpGreater, OpLess},
	},
	{
		Metric:      MetricNATR1m30,
		Label:       "NATR 1/30",
		ShortLabel:  "NATR 1/30",
		Description: "Средняя волатильность одной минутной свечи за последние 30 минутных свечей, в процентах к цене. Показывает, насколько монета размашиста в моменте.",
		Unit:        "percent",
		ValueSuffix: "%",
		Ops:         []string{OpGreater, OpLess},
	},
	{
		Metric:      MetricNATR5m14,
		Label:       "NATR 5/14",
		ShortLabel:  "NATR 5/14",
		Description: "Средняя волатильность одной пятиминутной свечи за последние 14 пятиминутных свечей, в процентах к цене. Сглаженнее минутного варианта.",
		Unit:        "percent",
		ValueSuffix: "%",
		Ops:         []string{OpGreater, OpLess},
	},
	{
		Metric:      MetricCorrelation,
		Label:       "Корреляция с BTC",
		ShortLabel:  "Корр.",
		Description: "От −1 до 1. Около единицы монета ходит за биткоином, около нуля живёт своей жизнью, ниже нуля идёт против. От выбранного отрезка не зависит.",
		Unit:        "ratio",
		ValueSuffix: "",
		MinValue:    floatPtr(-1),
		MaxValue:    floatPtr(1),
		Ops:         []string{OpGreater, OpLess},
	},
	{
		Metric:      MetricFundingRate,
		Label:       "Фандинг",
		ShortLabel:  "Фандинг",
		Description: "Текущая ставка финансирования в процентах. Плюс — платят лонги, минус — шорты. От выбранного отрезка не зависит.",
		Unit:        "percent",
		ValueSuffix: "%",
		Ops:         []string{OpRiseGreater, OpFallGreater, OpMoveGreater},
		OpLabels: map[string]string{
			OpRiseGreater: "положительный больше",
			OpFallGreater: "отрицательный больше",
			OpMoveGreater: "по модулю больше",
		},
		OpDescriptions: map[string]string{
			OpRiseGreater: "Ставка положительная и выше указанной — лонги платят шортам.",
			OpFallGreater: "Ставка отрицательная и по модулю больше указанной — шорты платят лонгам. Значение вводится положительным.",
			OpMoveGreater: "Ставка отклонилась от нуля больше указанного в любую сторону.",
		},
	},
}

var OpDescriptions = map[string]string{
	OpGreater:      "Значение больше указанного.",
	OpLess:         "Значение меньше указанного.",
	OpRatioGreater: "Значение во столько раз больше обычного для этой монеты. Обычное — это среднее за последние 24 отрезка того же размера: для окна в 15 минут сравнение идёт со средним за предыдущие 6 часов. Порог одинаково работает и на BTC, и на мелком альте, поэтому доступен только для окон, по которым хватает истории — до одного часа.",
	OpRiseGreater:  "Рост больше указанного.",
	OpFallGreater:  "Падение больше указанного. Значение вводится положительным.",
	OpMoveGreater:  "Движение в любую сторону больше указанного.",
}

var Ops = map[string]string{
	OpGreater:      "больше",
	OpLess:         "меньше",
	OpRatioGreater: "выше обычного",
	OpRiseGreater:  "рост больше",
	OpFallGreater:  "падение больше",
	OpMoveGreater:  "движение больше",
}

func metricSupportsOp(metric, op string) bool {
	for _, spec := range Metrics {
		if spec.Metric != metric {
			continue
		}
		for _, allowed := range spec.Ops {
			if allowed == op {
				return true
			}
		}
		return false
	}
	return false
}

func ratioSupported(metric string) bool {
	return metric == MetricVolumeUSD || metric == MetricTradeCount
}
