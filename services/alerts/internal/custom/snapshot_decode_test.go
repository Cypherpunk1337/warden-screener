package custom

import (
	"encoding/json"
	"math/rand"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func assertDecodeMatches(t *testing.T, data []byte) {
	t.Helper()
	var want, got snapshot
	wantErr := json.Unmarshal(data, &want)
	gotErr := decodeSnapshot(data, &got)
	if (wantErr == nil) != (gotErr == nil) {
		t.Fatalf("error mismatch: json=%v fast=%v\n%s", wantErr, gotErr, truncate(data))
	}
	if wantErr != nil {
		return
	}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("decoded snapshot differs\n%s", truncate(data))
	}
	p := snapshotParser{data: data}
	var direct snapshot
	if p.parseSnapshot(&direct) == nil && !reflect.DeepEqual(want, direct) {
		t.Fatalf("fast path differs from json\n%s", truncate(data))
	}
}

func truncate(data []byte) string {
	if len(data) > 400 {
		return string(data[:400]) + "..."
	}
	return string(data)
}

func TestDecodeSnapshotMatchesCapturedTraffic(t *testing.T) {
	msgs := loadWindowCapture(t)
	fast := 0
	for _, m := range msgs {
		assertDecodeMatches(t, m.Data)
		p := snapshotParser{data: m.Data}
		var s snapshot
		if p.parseSnapshot(&s) == nil {
			fast++
		}
	}
	if fast != len(msgs) {
		t.Fatalf("fast path used for %d of %d captured messages", fast, len(msgs))
	}
}

func randomFloatLiteral(rng *rand.Rand) string {
	switch rng.Intn(8) {
	case 0:
		return "0"
	case 1:
		return "-0"
	case 2:
		return strconv.FormatFloat(rng.NormFloat64()*1e-9, 'e', -1, 64)
	case 3:
		return strconv.FormatInt(rng.Int63n(1_000_000)-500_000, 10)
	case 4:
		return strconv.FormatFloat(rng.Float64()*1e12, 'f', -1, 64)
	case 5:
		return "1E+3"
	default:
		return strconv.FormatFloat(rng.NormFloat64()*100, 'f', -1, 64)
	}
}

func randomValues(rng *rand.Rand) string {
	fields := []string{"volume_usd", "buy_volume_usd", "sell_volume_usd", "delta_usd", "trade_count", "max_trade_usd", "price_change_pct", "range_pct", "avg_volume_usd", "expected_volume_usd", "expected_trade_count"}
	parts := make([]string, 0, len(fields)+3)
	for _, f := range fields {
		if rng.Intn(6) == 0 {
			continue
		}
		parts = append(parts, `"`+f+`":`+randomFloatLiteral(rng))
	}
	if rng.Intn(2) == 0 {
		parts = append(parts, `"max_trade_side":"`+[]string{"buy", "sell", ""}[rng.Intn(3)]+`"`)
	}
	if rng.Intn(3) == 0 {
		parts = append(parts, `"partial":`+[]string{"true", "false"}[rng.Intn(2)])
	}
	if rng.Intn(4) == 0 {
		parts = append(parts, `"partial_max":true`)
	}
	rng.Shuffle(len(parts), func(i, j int) { parts[i], parts[j] = parts[j], parts[i] })
	return "{" + strings.Join(parts, ",") + "}"
}

func randomItem(rng *rand.Rand) string {
	parts := []string{
		`"symbol":"SYM` + strconv.Itoa(rng.Intn(100)) + `USDT"`,
		`"base_asset":"SYM` + strconv.Itoa(rng.Intn(100)) + `"`,
		`"price":` + randomFloatLiteral(rng),
	}
	switch rng.Intn(6) {
	case 0:
		parts = append(parts, `"windows":null`)
	case 1:
		parts = append(parts, `"windows":{}`)
	default:
		ws := []string{"15s", "1m", "5m", "1h", "24h"}
		w := make([]string, 0, len(ws))
		for _, name := range ws {
			if rng.Intn(4) == 0 {
				continue
			}
			w = append(w, `"`+name+`":`+randomValues(rng))
		}
		parts = append(parts, `"windows":{`+strings.Join(w, ",")+`}`)
	}
	for _, f := range []string{"volume24h_usdt", "change24h_pct", "natr", "natr_1m_30", "natr_5m_14", "correlation", "funding_rate"} {
		switch rng.Intn(3) {
		case 0:
		case 1:
			parts = append(parts, `"`+f+`":null`)
		default:
			parts = append(parts, `"`+f+`":`+randomFloatLiteral(rng))
		}
	}
	rng.Shuffle(len(parts), func(i, j int) { parts[i], parts[j] = parts[j], parts[i] })
	return "{" + strings.Join(parts, ",") + "}"
}

func randomSnapshot(rng *rand.Rand) string {
	items := make([]string, rng.Intn(5))
	for i := range items {
		items[i] = randomItem(rng)
	}
	itemsJSON := "[" + strings.Join(items, ",") + "]"
	if rng.Intn(10) == 0 {
		itemsJSON = "null"
	}
	return `{"exchange":"gate","market_type":"spot","ts":` + strconv.FormatInt(rng.Int63n(2e12), 10) + `,"items":` + itemsJSON + `}`
}

func TestDecodeSnapshotMatchesJSONOnGeneratedInput(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	mutations := []func(string) string{
		func(s string) string { return s },
		func(s string) string { return strings.ReplaceAll(s, ",", " ,\n ") },
		func(s string) string { return strings.Replace(s, `"price":`, `"Price":`, 1) },
		func(s string) string { return strings.Replace(s, `"symbol":"SYM`, `"symbol":"SéM`, 1) },
		func(s string) string { return strings.Replace(s, `"symbol":"SYM`, `"symbol":"S\"M`, 1) },
		func(s string) string { return strings.Replace(s, `"symbol":"SYM`, `"symbol":"龙虾`, 1) },
		func(s string) string { return strings.Replace(s, `"base_asset":"SYM`, "\"base_asset\":\"\xff\xfe", 1) },
		func(s string) string { return strings.Replace(s, `"base_asset":"SYM`, `"base_asset":" `, 1) },
		func(s string) string { return strings.Replace(s, `"base_asset":"SYM`, "\"base_asset\":\" ", 1) },
		func(s string) string {
			return strings.Replace(s, `"exchange":"gate"`, `"exchange":"gate","extra":[1,{"a":null}]`, 1)
		},
		func(s string) string { return strings.Replace(s, `"ts":`, `"ts":1.5,"ts2":`, 1) },
		func(s string) string { return strings.Replace(s, `"price":`, `"price":"1",`+`"x":`, 1) },
		func(s string) string { return strings.Replace(s, `"partial":true`, `"partial":1`, 1) },
		func(s string) string { return strings.Replace(s, `"windows":{`, `"windows":{"dup":{},`, 1) },
		func(s string) string {
			return strings.Replace(s, `"windows":`, `"windows":{"9m":{"volume_usd":5}},"windows":`, 1)
		},
		func(s string) string { return strings.Replace(s, `"volume_usd":`, `"volume_usd":01`, 1) },
		func(s string) string { return strings.Replace(s, `"volume_usd":`, `"volume_usd":1e999,"z":`, 1) },
		func(s string) string { return s + " " },
		func(s string) string { return s + "x" },
		func(s string) string { return s[:len(s)/2] },
		func(s string) string { return strings.Replace(s, `"windows":{`, `"windows":{"1m":null,`, 1) },
		func(s string) string { return strings.Replace(s, `"funding_rate":`, `"funding_rate":true,"q":`, 1) },
	}
	for i := 0; i < 3000; i++ {
		base := randomSnapshot(rng)
		for _, m := range mutations {
			assertDecodeMatches(t, []byte(m(base)))
		}
	}
}
