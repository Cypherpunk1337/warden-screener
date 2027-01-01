package custom

import (
	"encoding/json"
	"errors"
	"strconv"
	"unicode/utf8"
	"unsafe"
)

var errSnapshotFallback = errors.New("snapshot needs generic decoding")

func decodeSnapshot(data []byte, snap *snapshot) error {
	var fast snapshot
	p := snapshotParser{data: data}
	if p.parseSnapshot(&fast) == nil {
		*snap = fast
		return nil
	}
	return json.Unmarshal(data, snap)
}

type snapshotParser struct {
	data []byte
	pos  int
}

func (p *snapshotParser) skipSpace() {
	for p.pos < len(p.data) {
		switch p.data[p.pos] {
		case ' ', '\t', '\n', '\r':
			p.pos++
		default:
			return
		}
	}
}

func (p *snapshotParser) consume(c byte) bool {
	p.skipSpace()
	if p.pos < len(p.data) && p.data[p.pos] == c {
		p.pos++
		return true
	}
	return false
}

func (p *snapshotParser) expect(c byte) error {
	if !p.consume(c) {
		return errSnapshotFallback
	}
	return nil
}

func (p *snapshotParser) consumeNull() bool {
	p.skipSpace()
	if len(p.data)-p.pos >= 4 && string(p.data[p.pos:p.pos+4]) == "null" {
		p.pos += 4
		return true
	}
	return false
}

func (p *snapshotParser) rawString() ([]byte, error) {
	p.skipSpace()
	if p.pos >= len(p.data) || p.data[p.pos] != '"' {
		return nil, errSnapshotFallback
	}
	start := p.pos + 1
	ascii := true
	for i := start; i < len(p.data); i++ {
		c := p.data[i]
		if c == '"' {
			if !ascii && !utf8.Valid(p.data[start:i]) {
				return nil, errSnapshotFallback
			}
			p.pos = i + 1
			return p.data[start:i], nil
		}
		if c == '\\' || c < 0x20 {
			return nil, errSnapshotFallback
		}
		if c >= 0x80 {
			ascii = false
		}
	}
	return nil, errSnapshotFallback
}

func (p *snapshotParser) stringValue() (string, error) {
	raw, err := p.rawString()
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (p *snapshotParser) numberBytes() []byte {
	p.skipSpace()
	start := p.pos
	for p.pos < len(p.data) {
		c := p.data[p.pos]
		if (c >= '0' && c <= '9') || c == '-' || c == '+' || c == '.' || c == 'e' || c == 'E' {
			p.pos++
			continue
		}
		break
	}
	return p.data[start:p.pos]
}

func validJSONNumber(b []byte) bool {
	i := 0
	if i < len(b) && b[i] == '-' {
		i++
	}
	if i >= len(b) {
		return false
	}
	if b[i] == '0' {
		i++
	} else if b[i] >= '1' && b[i] <= '9' {
		for i < len(b) && b[i] >= '0' && b[i] <= '9' {
			i++
		}
	} else {
		return false
	}
	if i < len(b) && b[i] == '.' {
		i++
		if i >= len(b) || b[i] < '0' || b[i] > '9' {
			return false
		}
		for i < len(b) && b[i] >= '0' && b[i] <= '9' {
			i++
		}
	}
	if i < len(b) && (b[i] == 'e' || b[i] == 'E') {
		i++
		if i < len(b) && (b[i] == '+' || b[i] == '-') {
			i++
		}
		if i >= len(b) || b[i] < '0' || b[i] > '9' {
			return false
		}
		for i < len(b) && b[i] >= '0' && b[i] <= '9' {
			i++
		}
	}
	return i == len(b)
}

func (p *snapshotParser) float() (float64, error) {
	b := p.numberBytes()
	if !validJSONNumber(b) {
		return 0, errSnapshotFallback
	}
	f, err := strconv.ParseFloat(unsafe.String(unsafe.SliceData(b), len(b)), 64)
	if err != nil {
		return 0, errSnapshotFallback
	}
	return f, nil
}

func (p *snapshotParser) int64() (int64, error) {
	b := p.numberBytes()
	if !validJSONNumber(b) {
		return 0, errSnapshotFallback
	}
	v, err := strconv.ParseInt(unsafe.String(unsafe.SliceData(b), len(b)), 10, 64)
	if err != nil {
		return 0, errSnapshotFallback
	}
	return v, nil
}

func (p *snapshotParser) optFloat() (*float64, error) {
	if p.consumeNull() {
		return nil, nil
	}
	f, err := p.float()
	if err != nil {
		return nil, err
	}
	return &f, nil
}

func (p *snapshotParser) bool() (bool, error) {
	p.skipSpace()
	rest := p.data[p.pos:]
	if len(rest) >= 4 && string(rest[:4]) == "true" {
		p.pos += 4
		return true, nil
	}
	if len(rest) >= 5 && string(rest[:5]) == "false" {
		p.pos += 5
		return false, nil
	}
	return false, errSnapshotFallback
}

func (p *snapshotParser) object(field func(key []byte) error) error {
	if err := p.expect('{'); err != nil {
		return err
	}
	if p.consume('}') {
		return nil
	}
	for {
		key, err := p.rawString()
		if err != nil {
			return err
		}
		if err := p.expect(':'); err != nil {
			return err
		}
		if err := field(key); err != nil {
			return err
		}
		if p.consume(',') {
			continue
		}
		return p.expect('}')
	}
}

func (p *snapshotParser) parseSnapshot(snap *snapshot) error {
	if err := p.object(func(key []byte) error {
		var err error
		switch string(key) {
		case "exchange":
			snap.Exchange, err = p.stringValue()
		case "market_type":
			snap.MarketType, err = p.stringValue()
		case "ts":
			snap.Timestamp, err = p.int64()
		case "items":
			err = p.parseItems(&snap.Items)
		default:
			err = errSnapshotFallback
		}
		return err
	}); err != nil {
		return err
	}
	p.skipSpace()
	if p.pos != len(p.data) {
		return errSnapshotFallback
	}
	return nil
}

func (p *snapshotParser) parseItems(items *[]snapshotItem) error {
	if p.consumeNull() {
		*items = nil
		return nil
	}
	if err := p.expect('['); err != nil {
		return err
	}
	out := make([]snapshotItem, 0, 128)
	if !p.consume(']') {
		for {
			var item snapshotItem
			if err := p.parseItem(&item); err != nil {
				return err
			}
			out = append(out, item)
			if p.consume(',') {
				continue
			}
			if err := p.expect(']'); err != nil {
				return err
			}
			break
		}
	}
	*items = out
	return nil
}

func (p *snapshotParser) parseItem(item *snapshotItem) error {
	return p.object(func(key []byte) error {
		var err error
		switch string(key) {
		case "symbol":
			item.Symbol, err = p.stringValue()
		case "base_asset":
			item.BaseAsset, err = p.stringValue()
		case "price":
			item.Price, err = p.float()
		case "windows":
			err = p.parseWindows(item)
		case "volume24h_usdt":
			item.Volume24hUSDT, err = p.optFloat()
		case "natr_1m_30":
			item.NATR1m30, err = p.optFloat()
		case "natr_5m_14":
			item.NATR5m14, err = p.optFloat()
		case "correlation":
			item.Correlation, err = p.optFloat()
		case "funding_rate":
			item.FundingRate, err = p.optFloat()
		case "change24h_pct", "natr":
			_, err = p.optFloat()
		default:
			err = errSnapshotFallback
		}
		return err
	})
}

func (p *snapshotParser) parseWindows(item *snapshotItem) error {
	if p.consumeNull() {
		item.Windows = nil
		return nil
	}
	if item.Windows == nil {
		item.Windows = make(map[string]windowValues, 12)
	}
	return p.object(func(key []byte) error {
		var v windowValues
		if err := p.parseValues(&v); err != nil {
			return err
		}
		item.Windows[string(key)] = v
		return nil
	})
}

func (p *snapshotParser) parseValues(v *windowValues) error {
	return p.object(func(key []byte) error {
		var err error
		switch string(key) {
		case "volume_usd":
			v.VolumeUSD, err = p.float()
		case "buy_volume_usd":
			v.BuyVolumeUSD, err = p.float()
		case "sell_volume_usd":
			v.SellVolumeUSD, err = p.float()
		case "delta_usd":
			v.DeltaUSD, err = p.float()
		case "trade_count":
			v.TradeCount, err = p.float()
		case "max_trade_usd":
			v.MaxTradeUSD, err = p.float()
		case "max_trade_side":
			v.MaxTradeSide, err = p.stringValue()
		case "price_change_pct":
			v.PriceChangePct, err = p.float()
		case "range_pct":
			v.RangePct, err = p.float()
		case "avg_volume_usd":
			v.AvgVolumeUSD, err = p.float()
		case "expected_volume_usd":
			v.ExpectedVolume, err = p.float()
		case "expected_trade_count":
			v.ExpectedTrades, err = p.float()
		case "partial":
			v.Partial, err = p.bool()
		case "partial_max":
			v.PartialMax, err = p.bool()
		default:
			err = errSnapshotFallback
		}
		return err
	})
}
