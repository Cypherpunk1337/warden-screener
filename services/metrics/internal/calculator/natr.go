package calculator

import "math"

type NatrCalculator struct {
	period    int
	prevClose *float64
	lastClose *float64
	trSum     float64
	trCount   int
	atr       *float64
}

func NewNatrCalculator(period int) *NatrCalculator {
	if period < 2 {
		period = 2
	}
	return &NatrCalculator{period: period}
}

func (c *NatrCalculator) Push(high, low, close float64) *float64 {
	if c.prevClose == nil {
		c.prevClose = &close
		c.lastClose = &close
		return nil
	}

	tr := trueRange(high, low, *c.prevClose)

	if c.atr == nil {
		c.trSum += tr
		c.trCount++
		if c.trCount >= c.period {
			atr := c.trSum / float64(c.period)
			c.atr = &atr
		}
	} else {
		atr := (*c.atr*float64(c.period-1) + tr) / float64(c.period)
		c.atr = &atr
	}

	c.prevClose = &close
	c.lastClose = &close
	return c.NATR()
}

func (c *NatrCalculator) NATR() *float64 {
	if c.atr == nil || c.lastClose == nil || *c.lastClose <= 0 {
		return nil
	}
	natr := 100.0 * *c.atr / *c.lastClose
	return &natr
}

func trueRange(high, low, prevClose float64) float64 {
	hl := high - low
	hp := math.Abs(high - prevClose)
	lp := math.Abs(low - prevClose)
	return max(hl, hp, lp)
}
