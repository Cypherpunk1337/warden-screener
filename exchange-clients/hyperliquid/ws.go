package hyperliquid

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"time"

	"warden/exchange-clients/client"
)

const (
	pingInterval    = 30 * time.Second
	dataTypeMarker  = `"channel":"`
	responseMarker  = `"channel":"subscriptionResponse"`
	errorMarker     = `"channel":"error"`
	postMarker      = `"channel":"post"`
	pongChannelName = `"channel":"pong"`
)

type Subscription struct {
	Type     string `json:"type"`
	Coin     string `json:"coin,omitempty"`
	Interval string `json:"interval,omitempty"`
}

type subscribeRequest struct {
	Method       string       `json:"method"`
	Subscription Subscription `json:"subscription"`
}

type pingRequest struct {
	Method string `json:"method"`
}

type Conn struct {
	ws *client.WSConn
}

func Dial(ctx context.Context, wsURL string) (*Conn, error) {
	ws, err := client.DialWS(ctx, wsURL)
	if err != nil {
		return nil, err
	}
	c := &Conn{ws: ws}
	go c.keepAlive(ctx)
	return c, nil
}

func (c *Conn) Subscribe(ctx context.Context, subs []Subscription) error {
	for _, sub := range subs {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := c.ws.WriteJSON(subscribeRequest{Method: "subscribe", Subscription: sub}); err != nil {
			return fmt.Errorf("subscribe %s %s: %w", sub.Type, sub.Coin, err)
		}
	}
	return nil
}

func (c *Conn) ReadMessage() ([]byte, error) {
	for {
		data, err := c.ws.ReadMessage()
		if err != nil {
			return nil, err
		}
		if !bytes.Contains(data, []byte(dataTypeMarker)) {
			continue
		}
		if bytes.Contains(data, []byte(responseMarker)) || bytes.Contains(data, []byte(pongChannelName)) || bytes.Contains(data, []byte(postMarker)) {
			continue
		}
		if bytes.Contains(data, []byte(errorMarker)) {
			return nil, fmt.Errorf("hyperliquid ws error: %s", truncate(data))
		}
		return data, nil
	}
}

func (c *Conn) Close() error {
	return c.ws.Close()
}

func (c *Conn) keepAlive(ctx context.Context) {
	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := c.ws.WriteJSON(pingRequest{Method: "ping"}); err != nil {
				return
			}
		}
	}
}

func ChannelOf(data []byte) string {
	idx := bytes.Index(data, []byte(dataTypeMarker))
	if idx < 0 {
		return ""
	}
	rest := data[idx+len(dataTypeMarker):]
	end := bytes.IndexByte(rest, '"')
	if end < 0 {
		return ""
	}
	return string(rest[:end])
}

func DecodeData(data []byte, dst any) error {
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return err
	}
	return json.Unmarshal(envelope.Data, dst)
}

func truncate(data []byte) string {
	const max = 200
	if len(data) > max {
		return string(data[:max])
	}
	return string(data)
}
