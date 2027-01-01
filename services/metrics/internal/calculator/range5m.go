package calculator

const range5mWindow = 5

type Range5mCalculator struct {
	points []rangePoint
}

type rangePoint struct {
	CloseTime int64
	High      float64
	Low       float64
	Close     float64
}

func NewRange5mCalculator() *Range5mCalculator {
	return &Range5mCalculator{}
}

func (c *Range5mCalculator) Push(closeTime int64, high, low, close float64) *float64 {
	if len(c.points) > 0 && c.points[len(c.points)-1].CloseTime == closeTime {
		c.points[len(c.points)-1] = rangePoint{closeTime, high, low, close}
	} else {
		c.points = append(c.points, rangePoint{closeTime, high, low, close})
		if len(c.points) > range5mWindow {
			c.points = c.points[len(c.points)-range5mWindow:]
		}
	}

	return c.Range()
}

func (c *Range5mCalculator) Range() *float64 {
	if len(c.points) < range5mWindow {
		return nil
	}

	closeLast := c.points[len(c.points)-1].Close
	if closeLast <= 0 {
		return nil
	}

	maxHigh := c.points[0].High
	minLow := c.points[0].Low
	for _, p := range c.points[1:] {
		if p.High > maxHigh {
			maxHigh = p.High
		}
		if p.Low < minLow {
			minLow = p.Low
		}
	}

	value := (maxHigh - minLow) / closeLast * 100.0
	if value == 0 && 1/value < 0 {
		zero := 0.0
		return &zero
	}
	return &value
}
