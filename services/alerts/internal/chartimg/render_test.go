package chartimg

import (
	"bytes"
	"errors"
	"image/png"
	"testing"
)

func TestRenderProducesPNG(t *testing.T) {
	data, err := Render(Chart{
		Title:      "SOLUSDT",
		IntervalMs: millisInMinute,
		Candles: []Candle{
			{OpenTime: 0, Open: 10, High: 12, Low: 9, Close: 11, QuoteVolume: 100},
			{OpenTime: millisInMinute, Open: 11, High: 11.5, Low: 8, Close: 9, QuoteVolume: 300},
		},
		Lines:   []PriceLine{{Price: 13, Color: ColorAsk, BadgeFill: FillAsk, Badge: "$1.2M"}},
		Bands:   []PriceBand{{From: 12.5, To: 13, Fill: FillAsk}},
		Trends:  []TrendLine{{T1Ms: 0, P1: 9, T2Ms: millisInMinute, P2: 10, Color: ColorAlert}},
		Markers: []Marker{{OpenTime: millisInMinute, Color: ColorDown, Above: true, Text: "-18.18%"}},
	})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got := img.Bounds().Dx(); got != width {
		t.Fatalf("width = %d, want %d", got, width)
	}
	if got := img.Bounds().Dy(); got != height {
		t.Fatalf("height = %d, want %d", got, height)
	}
}

func TestRenderRejectsEmptyCandles(t *testing.T) {
	if _, err := Render(Chart{IntervalMs: millisInMinute}); !errors.Is(err, ErrNoCandles) {
		t.Fatalf("err = %v, want ErrNoCandles", err)
	}
}

func TestPriceDecimals(t *testing.T) {
	tests := []struct {
		name  string
		price float64
		want  int
	}{
		{"integer", 104250, 0},
		{"two digits", 89.67, 2},
		{"small coin", 0.00001234, 8},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := priceDecimals([]Candle{{Open: tt.price, High: tt.price, Low: tt.price, Close: tt.price}})
			if got != tt.want {
				t.Fatalf("priceDecimals(%v) = %d, want %d", tt.price, got, tt.want)
			}
		})
	}
}
