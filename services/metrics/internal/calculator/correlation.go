package calculator

import "math"

const correlationPeriod = 20

type CorrelationCalculator struct {
	symbolCloses    []closePoint
	referenceCloses []closePoint
}

type closePoint struct {
	CloseTime int64
	Close     float64
}

func NewCorrelationCalculator() *CorrelationCalculator {
	return &CorrelationCalculator{}
}

func (c *CorrelationCalculator) PushSymbol(closeTime int64, close float64) {
	c.symbolCloses = appendBounded(c.symbolCloses, closePoint{closeTime, close}, correlationPeriod)
}

func (c *CorrelationCalculator) PushReference(closeTime int64, close float64) {
	c.referenceCloses = appendBounded(c.referenceCloses, closePoint{closeTime, close}, correlationPeriod)
}

func (c *CorrelationCalculator) Compute() *float64 {
	minRequired := correlationPeriod - 1
	if len(c.symbolCloses) < minRequired || len(c.referenceCloses) < minRequired {
		return nil
	}

	refByTime := make(map[int64]float64, len(c.referenceCloses))
	for _, p := range c.referenceCloses {
		refByTime[p.CloseTime] = p.Close
	}

	var left, right []float64
	for _, p := range c.symbolCloses {
		if ref, ok := refByTime[p.CloseTime]; ok {
			left = append(left, p.Close)
			right = append(right, ref)
		}
	}

	if len(left) < minRequired {
		return nil
	}

	if len(left) > correlationPeriod {
		left = left[len(left)-correlationPeriod:]
		right = right[len(right)-correlationPeriod:]
	}

	result := pearson(left, right)
	return result
}

func pearson(x, y []float64) *float64 {
	n := len(x)
	if n < 2 || n != len(y) {
		return nil
	}

	var sumX, sumY float64
	for i := 0; i < n; i++ {
		sumX += x[i]
		sumY += y[i]
	}
	meanX := sumX / float64(n)
	meanY := sumY / float64(n)

	var cov, varX, varY float64
	for i := 0; i < n; i++ {
		dx := x[i] - meanX
		dy := y[i] - meanY
		cov += dx * dy
		varX += dx * dx
		varY += dy * dy
	}

	if varX <= 0 || varY <= 0 {
		return nil
	}

	r := cov / math.Sqrt(varX*varY)
	r = math.Max(-1.0, math.Min(1.0, r))
	r = math.Round(r*100) / 100
	return &r
}

func appendBounded(s []closePoint, p closePoint, maxLen int) []closePoint {
	s = append(s, p)
	if len(s) > maxLen {
		s = s[len(s)-maxLen:]
	}
	return s
}
