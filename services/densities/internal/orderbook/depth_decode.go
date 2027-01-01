package orderbook

import "encoding/json"

func parseJSONInt(raw []byte) (int64, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	neg := raw[0] == '-'
	if neg {
		raw = raw[1:]
	}
	if len(raw) == 0 || len(raw) > 18 {
		return 0, false
	}
	var v int64
	for _, ch := range raw {
		if ch < '0' || ch > '9' {
			return 0, false
		}
		v = v*10 + int64(ch-'0')
	}
	if neg {
		v = -v
	}
	return v, true
}

func (c *jsonCursor) int64Value() (int64, bool) {
	raw, ok := c.rawNumber()
	if !ok {
		return 0, false
	}
	return parseJSONInt(raw)
}

func (c *jsonCursor) stringValue() (string, bool) {
	raw, ok := c.rawString()
	if !ok {
		return "", false
	}
	return string(raw), true
}

func (c *jsonCursor) priceQtyLevels() ([][]string, bool) {
	levels := [][]string{}
	ok := c.array(func() bool {
		level := []string{}
		idx := 0
		if !c.array(func() bool {
			if idx >= 2 {
				idx++
				return c.skipValue()
			}
			s, ok := c.stringValue()
			if !ok {
				return false
			}
			level = append(level, s)
			idx++
			return true
		}) {
			return false
		}
		levels = append(levels, level)
		return true
	})
	return levels, ok
}

func decodeOkxDepthFast(data []byte) (okxDepthMsg, bool) {
	var msg okxDepthMsg
	c := jsonCursor{data: data}
	ok := c.object(func(key []byte) bool {
		switch string(key) {
		case "arg":
			return c.object(func(key []byte) bool {
				var ok bool
				switch string(key) {
				case "channel":
					msg.Arg.Channel, ok = c.stringValue()
				case "instId":
					msg.Arg.InstId, ok = c.stringValue()
				default:
					ok = c.skipValue()
				}
				return ok
			})
		case "action":
			var ok bool
			msg.Action, ok = c.stringValue()
			return ok
		case "data":
			msg.Data = []okxDepthData{}
			return c.array(func() bool {
				var d okxDepthData
				if !c.object(func(key []byte) bool {
					var ok bool
					switch string(key) {
					case "asks":
						d.Asks, ok = c.priceQtyLevels()
					case "bids":
						d.Bids, ok = c.priceQtyLevels()
					case "ts":
						d.Ts, ok = c.stringValue()
					case "seqId":
						d.SeqID, ok = c.int64Value()
					case "prevSeqId":
						d.PrevSeqID, ok = c.int64Value()
					default:
						ok = c.skipValue()
					}
					return ok
				}) {
					return false
				}
				msg.Data = append(msg.Data, d)
				return true
			})
		default:
			return c.skipValue()
		}
	})
	return msg, ok && c.end()
}

func decodeOkxDepth(data []byte) (okxDepthMsg, error) {
	if msg, ok := decodeOkxDepthFast(data); ok {
		return msg, nil
	}
	var msg okxDepthMsg
	err := json.Unmarshal(data, &msg)
	return msg, err
}

func decodeKucoinFuturesDepthFast(data []byte) (kucoinFuturesDepthMsg, bool) {
	var msg kucoinFuturesDepthMsg
	c := jsonCursor{data: data}
	ok := c.object(func(key []byte) bool {
		switch string(key) {
		case "topic":
			var ok bool
			msg.Topic, ok = c.stringValue()
			return ok
		case "data":
			if c.peek() != '{' {
				return false
			}
			return c.object(func(key []byte) bool {
				var ok bool
				switch string(key) {
				case "sequence":
					msg.Data.Sequence, ok = c.int64Value()
				case "change":
					msg.Data.Change, ok = c.stringValue()
				case "timestamp":
					msg.Data.Timestamp, ok = c.int64Value()
				default:
					ok = c.skipValue()
				}
				return ok
			})
		default:
			return c.skipValue()
		}
	})
	return msg, ok && c.end()
}

func decodeKucoinFuturesDepth(data []byte) (kucoinFuturesDepthMsg, error) {
	if msg, ok := decodeKucoinFuturesDepthFast(data); ok {
		return msg, nil
	}
	var msg kucoinFuturesDepthMsg
	err := json.Unmarshal(data, &msg)
	return msg, err
}

func decodeKucoinSpotDepthFast(data []byte) (kucoinSpotDepthMsg, bool) {
	var msg kucoinSpotDepthMsg
	c := jsonCursor{data: data}
	ok := c.object(func(key []byte) bool {
		if string(key) != "data" {
			return c.skipValue()
		}
		if c.peek() != '{' {
			return false
		}
		d := &msg.Data
		return c.object(func(key []byte) bool {
			var ok bool
			switch string(key) {
			case "sequenceStart":
				d.SequenceStart, ok = c.int64Value()
			case "sequenceEnd":
				d.SequenceEnd, ok = c.int64Value()
			case "symbol":
				d.Symbol, ok = c.stringValue()
			case "time":
				d.Time, ok = c.int64Value()
			case "changes":
				if c.peek() != '{' {
					return false
				}
				ok = c.object(func(key []byte) bool {
					var ok bool
					switch string(key) {
					case "asks":
						d.Changes.Asks, ok = c.priceQtyLevels()
					case "bids":
						d.Changes.Bids, ok = c.priceQtyLevels()
					default:
						ok = c.skipValue()
					}
					return ok
				})
			default:
				ok = c.skipValue()
			}
			return ok
		})
	})
	return msg, ok && c.end()
}

func decodeKucoinSpotDepth(data []byte) (kucoinSpotDepthMsg, error) {
	if msg, ok := decodeKucoinSpotDepthFast(data); ok {
		return msg, nil
	}
	var msg kucoinSpotDepthMsg
	err := json.Unmarshal(data, &msg)
	return msg, err
}

type binanceDepthMsg struct {
	Event     string     `json:"e"`
	EventTime int64      `json:"E"`
	Symbol    string     `json:"s"`
	FirstID   int64      `json:"U"`
	FinalID   int64      `json:"u"`
	Bids      [][]string `json:"b"`
	Asks      [][]string `json:"a"`
}

func decodeBinanceDepthFast(data []byte) (binanceDepthMsg, bool) {
	var msg binanceDepthMsg
	c := jsonCursor{data: data}
	ok := c.object(func(key []byte) bool {
		var ok bool
		switch string(key) {
		case "e":
			msg.Event, ok = c.stringValue()
		case "E":
			msg.EventTime, ok = c.int64Value()
		case "s":
			msg.Symbol, ok = c.stringValue()
		case "U":
			msg.FirstID, ok = c.int64Value()
		case "u":
			msg.FinalID, ok = c.int64Value()
		case "b":
			msg.Bids, ok = c.priceQtyLevels()
		case "a":
			msg.Asks, ok = c.priceQtyLevels()
		default:
			ok = c.skipValue()
		}
		return ok
	})
	return msg, ok && c.end()
}

func decodeBinanceDepth(data []byte) (binanceDepthMsg, error) {
	if msg, ok := decodeBinanceDepthFast(data); ok {
		return msg, nil
	}
	var msg binanceDepthMsg
	err := json.Unmarshal(data, &msg)
	return msg, err
}

type bybitDepthMsg struct {
	Topic     string         `json:"topic"`
	Type      string         `json:"type"`
	Timestamp int64          `json:"ts"`
	Data      bybitDepthData `json:"data"`
}

type bybitDepthData struct {
	Symbol   string     `json:"s"`
	Bids     [][]string `json:"b"`
	Asks     [][]string `json:"a"`
	UpdateID int64      `json:"u"`
}

func decodeBybitDepthFast(data []byte) (bybitDepthMsg, bool) {
	var msg bybitDepthMsg
	c := jsonCursor{data: data}
	ok := c.object(func(key []byte) bool {
		var ok bool
		switch string(key) {
		case "topic":
			msg.Topic, ok = c.stringValue()
		case "type":
			msg.Type, ok = c.stringValue()
		case "ts":
			msg.Timestamp, ok = c.int64Value()
		case "data":
			if c.peek() != '{' {
				return false
			}
			ok = c.object(func(key []byte) bool {
				var ok bool
				switch string(key) {
				case "s":
					msg.Data.Symbol, ok = c.stringValue()
				case "b":
					msg.Data.Bids, ok = c.priceQtyLevels()
				case "a":
					msg.Data.Asks, ok = c.priceQtyLevels()
				case "u":
					msg.Data.UpdateID, ok = c.int64Value()
				default:
					ok = c.skipValue()
				}
				return ok
			})
		default:
			ok = c.skipValue()
		}
		return ok
	})
	return msg, ok && c.end()
}

func decodeBybitDepth(data []byte) (bybitDepthMsg, error) {
	if msg, ok := decodeBybitDepthFast(data); ok {
		return msg, nil
	}
	var msg bybitDepthMsg
	err := json.Unmarshal(data, &msg)
	return msg, err
}

func decodeBitgetDepthFast(data []byte) (bitgetDepthMsg, bool) {
	var msg bitgetDepthMsg
	c := jsonCursor{data: data}
	ok := c.object(func(key []byte) bool {
		var ok bool
		switch string(key) {
		case "action":
			msg.Action, ok = c.stringValue()
		case "arg":
			if c.peek() != '{' {
				return false
			}
			ok = c.object(func(key []byte) bool {
				var ok bool
				switch string(key) {
				case "instType":
					msg.Arg.InstType, ok = c.stringValue()
				case "channel":
					msg.Arg.Channel, ok = c.stringValue()
				case "instId":
					msg.Arg.InstId, ok = c.stringValue()
				default:
					ok = c.skipValue()
				}
				return ok
			})
		case "data":
			msg.Data = []bitgetDepthData{}
			ok = c.array(func() bool {
				var d bitgetDepthData
				if !c.object(func(key []byte) bool {
					var ok bool
					switch string(key) {
					case "bids":
						d.Bids, ok = c.priceQtyLevels()
					case "asks":
						d.Asks, ok = c.priceQtyLevels()
					case "ts":
						d.Ts, ok = c.stringValue()
					default:
						ok = c.skipValue()
					}
					return ok
				}) {
					return false
				}
				msg.Data = append(msg.Data, d)
				return true
			})
		default:
			ok = c.skipValue()
		}
		return ok
	})
	return msg, ok && c.end()
}

func decodeBitgetDepth(data []byte) (bitgetDepthMsg, error) {
	if msg, ok := decodeBitgetDepthFast(data); ok {
		return msg, nil
	}
	var msg bitgetDepthMsg
	err := json.Unmarshal(data, &msg)
	return msg, err
}

func (c *jsonCursor) boolValue() (bool, bool) {
	switch c.peek() {
	case 't':
		return true, c.literal("true")
	case 'f':
		return false, c.literal("false")
	}
	return false, false
}

func decodeGateDepthFast(data []byte) (gateDepthMsg, bool) {
	var msg gateDepthMsg
	c := jsonCursor{data: data}
	ok := c.object(func(key []byte) bool {
		var ok bool
		switch string(key) {
		case "channel":
			msg.Channel, ok = c.stringValue()
		case "result":
			if c.peek() != '{' {
				return false
			}
			r := &gateDepthResult{}
			msg.Result = r
			ok = c.object(func(key []byte) bool {
				var ok bool
				switch string(key) {
				case "t":
					r.T, ok = c.int64Value()
				case "full":
					r.Full, ok = c.boolValue()
				case "s":
					r.S, ok = c.stringValue()
				case "U":
					r.FirstUpdateID, ok = c.int64Value()
				case "u":
					r.LastUpdateID, ok = c.int64Value()
				case "b":
					r.Bids, ok = c.priceQtyLevels()
				case "a":
					r.Asks, ok = c.priceQtyLevels()
				default:
					ok = c.skipValue()
				}
				return ok
			})
		default:
			ok = c.skipValue()
		}
		return ok
	})
	return msg, ok && c.end()
}

func decodeGateDepth(data []byte) (gateDepthMsg, error) {
	if msg, ok := decodeGateDepthFast(data); ok {
		return msg, nil
	}
	var msg gateDepthMsg
	err := json.Unmarshal(data, &msg)
	return msg, err
}
