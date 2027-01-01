package stream

import (
	"bytes"
	"strconv"
	"unsafe"
)

type bybitPriceSize struct {
	price float64
	size  float64
}

type bybitMessage struct {
	topic     []byte
	msgType   []byte
	hasData   bool
	buyLmt    float64
	sellLmt   float64
	bid1Price float64
	ask1Price float64
	bids      []bybitPriceSize
	asks      []bybitPriceSize
}

type bybitScanner struct {
	data []byte
	pos  int
}

func (s *bybitScanner) skipSpace() {
	for s.pos < len(s.data) {
		switch s.data[s.pos] {
		case ' ', '\t', '\n', '\r':
			s.pos++
		default:
			return
		}
	}
}

func (s *bybitScanner) consume(c byte) bool {
	s.skipSpace()
	if s.pos < len(s.data) && s.data[s.pos] == c {
		s.pos++
		return true
	}
	return false
}

func (s *bybitScanner) peek() byte {
	s.skipSpace()
	if s.pos < len(s.data) {
		return s.data[s.pos]
	}
	return 0
}

func (s *bybitScanner) str() ([]byte, bool) {
	s.skipSpace()
	if s.pos >= len(s.data) || s.data[s.pos] != '"' {
		return nil, false
	}
	start := s.pos + 1
	for i := start; i < len(s.data); i++ {
		c := s.data[i]
		if c == '"' {
			s.pos = i + 1
			return s.data[start:i], true
		}
		if c == '\\' || c < 0x20 || c >= 0x80 {
			return nil, false
		}
	}
	return nil, false
}

func (s *bybitScanner) number() bool {
	s.skipSpace()
	b := s.data[s.pos:]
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
	s.pos += i
	return true
}

func (s *bybitScanner) literal(lit string) bool {
	s.skipSpace()
	if len(s.data)-s.pos >= len(lit) && string(s.data[s.pos:s.pos+len(lit)]) == lit {
		s.pos += len(lit)
		return true
	}
	return false
}

func (s *bybitScanner) skipValue(depth int) bool {
	if depth > 32 {
		return false
	}
	switch s.peek() {
	case '"':
		_, ok := s.str()
		return ok
	case '{':
		return s.object(func(key []byte) bool { return s.skipValue(depth + 1) })
	case '[':
		s.pos++
		if s.consume(']') {
			return true
		}
		for {
			if !s.skipValue(depth + 1) {
				return false
			}
			if s.consume(',') {
				continue
			}
			return s.consume(']')
		}
	case 't':
		return s.literal("true")
	case 'f':
		return s.literal("false")
	case 'n':
		return s.literal("null")
	default:
		return s.number()
	}
}

func (s *bybitScanner) object(field func(key []byte) bool) bool {
	if !s.consume('{') {
		return false
	}
	if s.consume('}') {
		return true
	}
	for {
		key, ok := s.str()
		if !ok || !s.consume(':') || !field(key) {
			return false
		}
		if s.consume(',') {
			continue
		}
		return s.consume('}')
	}
}

func foldsTo(key []byte, names ...string) bool {
	for _, name := range names {
		if string(key) != name && bytes.EqualFold(key, []byte(name)) {
			return true
		}
	}
	return false
}

func parseFloatBytes(b []byte) float64 {
	if len(b) == 0 {
		return 0
	}
	v, err := strconv.ParseFloat(unsafe.String(unsafe.SliceData(b), len(b)), 64)
	if err != nil {
		return 0
	}
	return v
}

func (s *bybitScanner) stringField(dst *float64) bool {
	v, ok := s.str()
	if !ok {
		return false
	}
	*dst = parseFloatBytes(v)
	return true
}

func (s *bybitScanner) levels(dst []bybitPriceSize) ([]bybitPriceSize, bool) {
	dst = dst[:0]
	if !s.consume('[') {
		return nil, false
	}
	if s.consume(']') {
		return dst, true
	}
	for {
		if !s.consume('[') {
			return nil, false
		}
		var fields [2][]byte
		n := 0
		if !s.consume(']') {
			for {
				v, ok := s.str()
				if !ok {
					return nil, false
				}
				if n < 2 {
					fields[n] = v
				}
				n++
				if s.consume(',') {
					continue
				}
				if !s.consume(']') {
					return nil, false
				}
				break
			}
		}
		if n >= 2 {
			dst = append(dst, bybitPriceSize{price: parseFloatBytes(fields[0]), size: parseFloatBytes(fields[1])})
		}
		if s.consume(',') {
			continue
		}
		if !s.consume(']') {
			return nil, false
		}
		return dst, true
	}
}

func parseBybitMessage(raw []byte, msg *bybitMessage) bool {
	s := bybitScanner{data: raw}
	bids, asks := msg.bids[:0], msg.asks[:0]
	*msg = bybitMessage{bids: bids, asks: asks}
	var seenTopic, seenType bool
	ok := s.object(func(key []byte) bool {
		switch string(key) {
		case "topic":
			if seenTopic {
				return false
			}
			seenTopic = true
			v, ok := s.str()
			msg.topic = v
			return ok && len(v) > 0
		case "type":
			if seenType {
				return false
			}
			seenType = true
			v, ok := s.str()
			msg.msgType = v
			return ok
		case "data":
			if msg.hasData || !seenTopic {
				return false
			}
			msg.hasData = true
			return parseBybitData(&s, msg)
		}
		if foldsTo(key, "topic", "type", "data") {
			return false
		}
		return s.skipValue(0)
	})
	if !ok || !seenTopic {
		return false
	}
	s.skipSpace()
	return s.pos == len(raw)
}

func parseBybitData(s *bybitScanner, msg *bybitMessage) bool {
	channel, _, ok := splitBybitTopicBytes(msg.topic)
	if !ok {
		return s.peek() != 'n' && s.skipValue(0)
	}
	switch string(channel) {
	case "priceLimit":
		return s.peek() == '{' && s.object(func(key []byte) bool {
			switch string(key) {
			case "buyLmt":
				return s.stringField(&msg.buyLmt)
			case "sellLmt":
				return s.stringField(&msg.sellLmt)
			}
			return !foldsTo(key, "buyLmt", "sellLmt") && s.skipValue(0)
		})
	case "tickers":
		return s.peek() == '{' && s.object(func(key []byte) bool {
			switch string(key) {
			case "bid1Price":
				return s.stringField(&msg.bid1Price)
			case "ask1Price":
				return s.stringField(&msg.ask1Price)
			}
			return !foldsTo(key, "bid1Price", "ask1Price") && s.skipValue(0)
		})
	case "orderbook":
		return s.peek() == '{' && s.object(func(key []byte) bool {
			var ok bool
			switch string(key) {
			case "b":
				msg.bids, ok = s.levels(msg.bids)
				return ok
			case "a":
				msg.asks, ok = s.levels(msg.asks)
				return ok
			}
			return !foldsTo(key, "b", "a") && s.skipValue(0)
		})
	}
	return s.peek() != 'n' && s.skipValue(0)
}

func splitBybitTopicBytes(topic []byte) ([]byte, []byte, bool) {
	head := bytes.IndexByte(topic, '.')
	tail := bytes.LastIndexByte(topic, '.')
	if head <= 0 || tail+1 >= len(topic) {
		return nil, nil, false
	}
	return topic[:head], topic[tail+1:], true
}
