package detector

import "math"

func DeviationPercent(levelPrice, testPrice float64) float64 {
	if levelPrice <= 0 {
		return 0
	}
	return math.Abs(testPrice-levelPrice) / levelPrice * 100.0
}
