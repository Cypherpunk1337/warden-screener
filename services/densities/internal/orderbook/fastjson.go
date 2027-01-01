package orderbook

type jsonCursor struct {
	data []byte
	pos  int
}

func (c *jsonCursor) skipSpace() {
	for c.pos < len(c.data) {
		switch c.data[c.pos] {
		case ' ', '\t', '\n', '\r':
			c.pos++
		default:
			return
		}
	}
}

func (c *jsonCursor) consume(ch byte) bool {
	c.skipSpace()
	if c.pos < len(c.data) && c.data[c.pos] == ch {
		c.pos++
		return true
	}
	return false
}

func (c *jsonCursor) peek() byte {
	c.skipSpace()
	if c.pos < len(c.data) {
		return c.data[c.pos]
	}
	return 0
}

func (c *jsonCursor) rawString() ([]byte, bool) {
	if !c.consume('"') {
		return nil, false
	}
	start := c.pos
	for c.pos < len(c.data) {
		switch c.data[c.pos] {
		case '"':
			s := c.data[start:c.pos]
			c.pos++
			return s, true
		case '\\':
			return nil, false
		default:
			if c.data[c.pos] < 0x20 {
				return nil, false
			}
			c.pos++
		}
	}
	return nil, false
}

func (c *jsonCursor) rawNumber() ([]byte, bool) {
	c.skipSpace()
	start := c.pos
	for c.pos < len(c.data) {
		ch := c.data[c.pos]
		if (ch >= '0' && ch <= '9') || ch == '-' || ch == '+' || ch == '.' || ch == 'e' || ch == 'E' {
			c.pos++
			continue
		}
		break
	}
	if c.pos == start {
		return nil, false
	}
	return c.data[start:c.pos], true
}

func (c *jsonCursor) skipValue() bool {
	switch c.peek() {
	case '"':
		_, ok := c.rawString()
		return ok
	case '{':
		c.pos++
		if c.consume('}') {
			return true
		}
		for {
			if _, ok := c.rawString(); !ok {
				return false
			}
			if !c.consume(':') || !c.skipValue() {
				return false
			}
			if c.consume(',') {
				continue
			}
			return c.consume('}')
		}
	case '[':
		c.pos++
		if c.consume(']') {
			return true
		}
		for {
			if !c.skipValue() {
				return false
			}
			if c.consume(',') {
				continue
			}
			return c.consume(']')
		}
	case 't':
		return c.literal("true")
	case 'f':
		return c.literal("false")
	case 'n':
		return c.literal("null")
	default:
		_, ok := c.rawNumber()
		return ok
	}
}

func (c *jsonCursor) literal(word string) bool {
	if len(c.data)-c.pos < len(word) || string(c.data[c.pos:c.pos+len(word)]) != word {
		return false
	}
	c.pos += len(word)
	return true
}

func (c *jsonCursor) object(field func(key []byte) bool) bool {
	if !c.consume('{') {
		return false
	}
	if c.consume('}') {
		return true
	}
	for {
		key, ok := c.rawString()
		if !ok || !c.consume(':') || !field(key) {
			return false
		}
		if c.consume(',') {
			continue
		}
		return c.consume('}')
	}
}

func (c *jsonCursor) array(item func() bool) bool {
	if !c.consume('[') {
		return false
	}
	if c.consume(']') {
		return true
	}
	for {
		if !item() {
			return false
		}
		if c.consume(',') {
			continue
		}
		return c.consume(']')
	}
}

func (c *jsonCursor) end() bool {
	c.skipSpace()
	return c.pos == len(c.data)
}
