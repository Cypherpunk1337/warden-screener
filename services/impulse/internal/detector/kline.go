package detector

type KlineImpulse struct {
	Symbol    string
	Direction string
	Percent   float64
	Interval  string
	Timestamp int64
}

type KlineDetector struct {
	threshold1m float64
	threshold5m float64
	onImpulse   func(KlineImpulse)
}

func NewKlineDetector(threshold1m, threshold5m float64, onImpulse func(KlineImpulse)) *KlineDetector {
	return &KlineDetector{
		threshold1m: threshold1m,
		threshold5m: threshold5m,
		onImpulse:   onImpulse,
	}
}

func (d *KlineDetector) ProcessCandle(symbol, interval string, open, high, low, close float64, closeTime int64) {
	if low == 0 {
		return
	}

	percent := (high - low) / low * 100

	var threshold float64
	switch interval {
	case "1m":
		threshold = d.threshold1m
	case "5m":
		threshold = d.threshold5m
	default:
		return
	}

	if percent < threshold {
		return
	}

	direction := "long"
	if close < open {
		direction = "short"
		percent = -percent
	}

	d.onImpulse(KlineImpulse{
		Symbol:    symbol,
		Direction: direction,
		Percent:   percent,
		Interval:  interval,
		Timestamp: closeTime,
	})
}
