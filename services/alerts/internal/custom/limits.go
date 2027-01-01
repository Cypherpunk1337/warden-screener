package custom

import (
	"fmt"
	"strings"
)

type Limits struct {
	windows       []WindowSpec
	conditionsMax int
}

type LimitsConfig struct {
	Windows       string
	ConditionsMax int
}

func NewLimits(cfg LimitsConfig) (*Limits, error) {
	windows, err := parseWindowSpecs(cfg.Windows)
	if err != nil {
		return nil, fmt.Errorf("windows: %w", err)
	}
	if cfg.ConditionsMax <= 0 {
		return nil, fmt.Errorf("conditions max must be positive")
	}

	return &Limits{
		windows:       windows,
		conditionsMax: cfg.ConditionsMax,
	}, nil
}

const baselinePeriods = 24

func parseWindowSpecs(raw string) ([]WindowSpec, error) {
	var out []WindowSpec
	longestMinutes := 0
	for _, part := range strings.Split(raw, ",") {
		window := strings.TrimSpace(part)
		if window == "" {
			continue
		}
		seconds, err := WindowSeconds(window)
		if err != nil {
			return nil, err
		}
		minutes := (seconds + 59) / 60
		if minutes > longestMinutes {
			longestMinutes = minutes
		}
		out = append(out, WindowSpec{Window: window, Label: windowLabel(window, seconds), Seconds: seconds})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no windows configured")
	}

	for i := range out {
		minutes := (out[i].Seconds + 59) / 60
		out[i].SupportsRatio = minutes*baselinePeriods <= longestMinutes
	}
	return out, nil
}

func WindowLabel(window string) string {
	seconds, err := WindowSeconds(window)
	if err != nil {
		return window
	}
	return windowLabel(window, seconds)
}

func windowLabel(window string, seconds int) string {
	switch {
	case seconds < 60:
		return fmt.Sprintf("%d сек", seconds)
	case seconds < 3600:
		return fmt.Sprintf("%d мин", seconds/60)
	default:
		return fmt.Sprintf("%d ч", seconds/3600)
	}
}

func WindowShortLabel(window string) string {
	seconds, err := WindowSeconds(window)
	if err != nil {
		return window
	}
	switch {
	case seconds < 60:
		return fmt.Sprintf("%dс", seconds)
	case seconds < 3600:
		return fmt.Sprintf("%dм", seconds/60)
	default:
		return fmt.Sprintf("%dч", seconds/3600)
	}
}

func (l *Limits) ConditionsMax() int {
	return l.conditionsMax
}

func (l *Limits) ValidWindow(window string) bool {
	for _, spec := range l.windows {
		if spec.Window == window {
			return true
		}
	}
	return false
}

func (l *Limits) WindowSupportsRatio(window string) bool {
	for _, spec := range l.windows {
		if spec.Window == window {
			return spec.SupportsRatio
		}
	}
	return false
}

func (l *Limits) WindowList() []WindowSpec {
	return l.windows
}

func ValidMetric(metric string) bool {
	for _, spec := range Metrics {
		if spec.Metric == metric {
			return true
		}
	}
	return false
}

func ValidOp(metric, op string) bool {
	if op == OpRatioGreater && !ratioSupported(metric) {
		return false
	}
	return metricSupportsOp(metric, op)
}
