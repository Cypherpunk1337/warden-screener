package window

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
)

func appendJSONFloat(dst []byte, f float64) ([]byte, error) {
	if math.IsInf(f, 0) || math.IsNaN(f) {
		return nil, fmt.Errorf("unsupported float value %v", f)
	}

	format := byte('f')
	abs := math.Abs(f)
	if abs != 0 && (abs < 1e-6 || abs >= 1e21) {
		format = 'e'
	}

	dst = strconv.AppendFloat(dst, f, format, -1, 64)
	if format == 'e' {
		n := len(dst)
		if n >= 4 && dst[n-4] == 'e' && dst[n-3] == '-' && dst[n-2] == '0' {
			dst[n-2] = dst[n-1]
			dst = dst[:n-1]
		}
	}
	return dst, nil
}

func appendJSONString(dst []byte, s string) []byte {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c > 0x7e || c == '"' || c == '\\' || c == '<' || c == '>' || c == '&' {
			escaped, err := json.Marshal(s)
			if err != nil {
				return append(dst, '"', '"')
			}
			return append(dst, escaped...)
		}
	}
	dst = append(dst, '"')
	dst = append(dst, s...)
	return append(dst, '"')
}

func appendOptFloat(dst []byte, key string, v *float64) ([]byte, error) {
	if v == nil {
		return dst, nil
	}
	dst = append(dst, key...)
	return appendJSONFloat(dst, *v)
}

func appendValues(dst []byte, v *Values) ([]byte, error) {
	var err error

	dst = append(dst, `{"volume_usd":`...)
	if dst, err = appendJSONFloat(dst, v.VolumeUSD); err != nil {
		return nil, err
	}
	dst = append(dst, `,"buy_volume_usd":`...)
	if dst, err = appendJSONFloat(dst, v.BuyVolumeUSD); err != nil {
		return nil, err
	}
	dst = append(dst, `,"sell_volume_usd":`...)
	if dst, err = appendJSONFloat(dst, v.SellVolumeUSD); err != nil {
		return nil, err
	}
	dst = append(dst, `,"delta_usd":`...)
	if dst, err = appendJSONFloat(dst, v.DeltaUSD); err != nil {
		return nil, err
	}
	dst = append(dst, `,"trade_count":`...)
	dst = strconv.AppendInt(dst, v.TradeCount, 10)
	dst = append(dst, `,"max_trade_usd":`...)
	if dst, err = appendJSONFloat(dst, v.MaxTradeUSD); err != nil {
		return nil, err
	}
	if v.MaxTradeSide != "" {
		dst = append(dst, `,"max_trade_side":`...)
		dst = appendJSONString(dst, v.MaxTradeSide)
	}
	dst = append(dst, `,"price_change_pct":`...)
	if dst, err = appendJSONFloat(dst, v.PriceChangePct); err != nil {
		return nil, err
	}
	dst = append(dst, `,"range_pct":`...)
	if dst, err = appendJSONFloat(dst, v.RangePct); err != nil {
		return nil, err
	}
	dst = append(dst, `,"avg_volume_usd":`...)
	if dst, err = appendJSONFloat(dst, v.AvgVolumeUSD); err != nil {
		return nil, err
	}
	if v.ExpectedVolume != 0 {
		dst = append(dst, `,"expected_volume_usd":`...)
		if dst, err = appendJSONFloat(dst, v.ExpectedVolume); err != nil {
			return nil, err
		}
	}
	if v.ExpectedTrades != 0 {
		dst = append(dst, `,"expected_trade_count":`...)
		if dst, err = appendJSONFloat(dst, v.ExpectedTrades); err != nil {
			return nil, err
		}
	}
	if v.Partial {
		dst = append(dst, `,"partial":true`...)
	}
	if v.PartialMax {
		dst = append(dst, `,"partial_max":true`...)
	}
	return append(dst, '}'), nil
}

func (p *Publisher) appendItem(dst []byte, it *SymbolItem) ([]byte, error) {
	var err error

	dst = append(dst, `{"symbol":`...)
	dst = appendJSONString(dst, it.Symbol)
	dst = append(dst, `,"base_asset":`...)
	dst = appendJSONString(dst, it.BaseAsset)
	dst = append(dst, `,"price":`...)
	if dst, err = appendJSONFloat(dst, it.Price); err != nil {
		return nil, err
	}

	dst = append(dst, `,"windows":`...)
	if it.Windows == nil {
		dst = append(dst, `null`...)
	} else {
		dst = append(dst, '{')
		written := 0
		for _, idx := range p.windowOrder {
			if idx < len(p.windowEnabled) && !p.windowEnabled[idx] {
				continue
			}
			if written > 0 {
				dst = append(dst, ',')
			}
			written++
			dst = append(dst, p.windowKeys[idx]...)
			if dst, err = appendValues(dst, &it.Windows[idx]); err != nil {
				return nil, err
			}
		}
		dst = append(dst, '}')
	}

	if dst, err = appendOptFloat(dst, `,"volume24h_usdt":`, it.Volume24hUSDT); err != nil {
		return nil, err
	}
	if dst, err = appendOptFloat(dst, `,"change24h_pct":`, it.Change24hPct); err != nil {
		return nil, err
	}
	if dst, err = appendOptFloat(dst, `,"natr":`, it.NATR); err != nil {
		return nil, err
	}
	if dst, err = appendOptFloat(dst, `,"natr_1m_30":`, it.NATR1m30); err != nil {
		return nil, err
	}
	if dst, err = appendOptFloat(dst, `,"natr_5m_14":`, it.NATR5m14); err != nil {
		return nil, err
	}
	if dst, err = appendOptFloat(dst, `,"correlation":`, it.Correlation); err != nil {
		return nil, err
	}
	if dst, err = appendOptFloat(dst, `,"funding_rate":`, it.FundingRate); err != nil {
		return nil, err
	}
	return append(dst, '}'), nil
}

func (p *Publisher) appendSnapshot(dst []byte, items []SymbolItem, ts int64) ([]byte, error) {
	dst = append(dst, p.envelopePrefix...)
	dst = strconv.AppendInt(dst, ts, 10)
	dst = append(dst, `,"items":`...)

	if items == nil {
		return append(dst, `null}`...), nil
	}

	var err error
	dst = append(dst, '[')
	for i := range items {
		if i > 0 {
			dst = append(dst, ',')
		}
		if dst, err = p.appendItem(dst, &items[i]); err != nil {
			return nil, err
		}
	}
	return append(dst, ']', '}'), nil
}
