package client

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sync"

	"github.com/gorilla/websocket"
)

type WSConn struct {
	mu   sync.Mutex
	conn *websocket.Conn
	url  string
}

func DialWS(ctx context.Context, url string) (*WSConn, error) {
	return DialWSVia(ctx, url, nil)
}

func DialWSVia(ctx context.Context, wsURL string, proxy *url.URL) (*WSConn, error) {
	dialer := *websocket.DefaultDialer
	if proxy != nil {
		dialer.Proxy = http.ProxyURL(proxy)
	}
	conn, _, err := dialer.DialContext(ctx, wsURL, nil)
	if err != nil {
		if proxy != nil {
			return nil, fmt.Errorf("ws dial %s via %s: %w", wsURL, proxy.Host, err)
		}
		return nil, fmt.Errorf("ws dial %s: %w", wsURL, err)
	}
	return &WSConn{conn: conn, url: wsURL}, nil
}

func (c *WSConn) WriteJSON(v any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.conn.WriteJSON(v)
}

func (c *WSConn) WriteText(data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.conn.WriteMessage(websocket.TextMessage, data)
}

const StreamBuffer = 1024

var wsReadBuffers = sync.Pool{New: func() any { return new(bytes.Buffer) }}

func (c *WSConn) ReadMessage() ([]byte, error) {
	_, reader, err := c.conn.NextReader()
	if err != nil {
		return nil, err
	}
	buf := wsReadBuffers.Get().(*bytes.Buffer)
	buf.Reset()
	defer wsReadBuffers.Put(buf)
	if _, err := buf.ReadFrom(reader); err != nil {
		return nil, err
	}
	data := make([]byte, buf.Len())
	copy(data, buf.Bytes())
	return data, nil
}

func (c *WSConn) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.conn.Close()
}
