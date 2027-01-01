package window

import (
	"encoding/json"
	"math"
	"math/rand"
	"testing"
)

func TestAppendJSONFloatMatchesStdlib(t *testing.T) {
	var cases []float64
	cases = append(cases,
		0, -0.0, 1, -1, 0.5, 1e-6, 9.999999999e-7, 1e-7, 1e-20, 1e-300, 5e-324,
		1e20, 1e21, 1.0000001e21, 1e22, 1e100, math.MaxFloat64, math.SmallestNonzeroFloat64,
		100.0/3.0, 2462498927.192692, -12.540448743181297, 0.1, 0.2, 0.3, 1.0/3.0,
	)
	r := rand.New(rand.NewSource(7))
	for i := 0; i < 400000; i++ {
		switch i % 5 {
		case 0:
			cases = append(cases, r.NormFloat64()*math.Pow(10, float64(r.Intn(60)-30)))
		case 1:
			cases = append(cases, r.Float64()*1e9)
		case 2:
			cases = append(cases, math.Float64frombits(r.Uint64()))
		case 3:
			cases = append(cases, float64(r.Intn(1000000))/float64(1+r.Intn(1000)))
		case 4:
			cases = append(cases, r.Float64()*math.Pow(10, float64(r.Intn(44)-22)))
		}
	}

	checked := 0
	for _, f := range cases {
		if math.IsNaN(f) || math.IsInf(f, 0) {
			if _, err := appendJSONFloat(nil, f); err == nil {
				t.Fatalf("expected error for %v", f)
			}
			continue
		}
		want, err := json.Marshal(f)
		if err != nil {
			t.Fatal(err)
		}
		got, err := appendJSONFloat(nil, f)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Fatalf("float %x: got %s want %s", math.Float64bits(f), got, want)
		}
		checked++
	}
	t.Logf("проверено значений: %d", checked)
}

func TestAppendJSONStringMatchesStdlib(t *testing.T) {
	cases := []string{
		"", "BTCUSDT", "BTC-USDT-SWAP", "1000PEPE_USDT", "buy", "sell",
		"a\"b", "a\\b", "a<b>c&d", "line\nbreak", "tab\there", "\x00\x01\x1f",
		"юникод", "emoji😀", "  ", "del\x7f", "\xff\xfe",
	}
	r := rand.New(rand.NewSource(11))
	for i := 0; i < 20000; i++ {
		n := r.Intn(24)
		b := make([]byte, n)
		for j := range b {
			b[j] = byte(r.Intn(256))
		}
		cases = append(cases, string(b))
	}
	for _, s := range cases {
		want, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		got := appendJSONString(nil, s)
		if string(got) != string(want) {
			t.Fatalf("string %q: got %s want %s", s, got, want)
		}
	}
}
