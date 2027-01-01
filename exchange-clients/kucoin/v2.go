package kucoin

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"warden/exchange-clients/client"
)

const (
	V2TopicsPerConn   = 200
	v2PingInterval    = 18 * time.Second
	v2MessageInterval = 110 * time.Millisecond
)

type V2Request struct {
	ID        string `json:"id"`
	Action    string `json:"action"`
	Channel   string `json:"channel"`
	TradeType string `json:"tradeType,omitempty"`
	Symbol    string `json:"symbol,omitempty"`
	Depth     string `json:"depth,omitempty"`
	Interval  string `json:"interval,omitempty"`
}

type V2Conn struct {
	*client.WSConn
	paceMu   sync.Mutex
	nextSlot time.Time
}

var (
	v2DataMarker   = []byte(`{"T":`)
	v2FailedMarker = []byte(`"result":false`)
)

func DialV2(ctx context.Context, url string) (*V2Conn, error) {
	conn, err := client.DialWS(ctx, url)
	if err != nil {
		return nil, err
	}
	c := &V2Conn{WSConn: conn}
	go c.heartbeat(ctx)
	return c, nil
}

func (c *V2Conn) wait(ctx context.Context) bool {
	c.paceMu.Lock()
	now := time.Now()
	if c.nextSlot.Before(now) {
		c.nextSlot = now
	}
	slot := c.nextSlot
	c.nextSlot = slot.Add(v2MessageInterval)
	c.paceMu.Unlock()

	delay := time.Until(slot)
	if delay <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}

func (c *V2Conn) heartbeat(ctx context.Context) {
	ticker := time.NewTicker(v2PingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if !c.wait(ctx) {
				return
			}
			ping := []byte(`{"id":"` + strconv.FormatInt(nextID.Add(1), 10) + `","op":"ping"}`)
			if err := c.WriteText(ping); err != nil {
				slog.Warn("kucoin v2 heartbeat: ping failed", "error", err)
				return
			}
		}
	}
}

func (c *V2Conn) Send(ctx context.Context, req V2Request) error {
	if !c.wait(ctx) {
		return ctx.Err()
	}
	if req.ID == "" {
		req.ID = strconv.FormatInt(nextID.Add(1), 10)
	}
	return c.WriteJSON(req)
}

func (c *V2Conn) SendAll(ctx context.Context, reqs []V2Request) error {
	for _, req := range reqs {
		if err := c.Send(ctx, req); err != nil {
			return err
		}
	}
	return nil
}

func (c *V2Conn) ReadMessage() ([]byte, error) {
	data, err := c.WSConn.ReadMessage()
	if err != nil {
		return nil, err
	}
	if bytes.HasPrefix(data, v2DataMarker) {
		return data, nil
	}
	if bytes.Contains(data, v2FailedMarker) {
		var resp struct {
			ID     string `json:"id"`
			Reason string `json:"reason"`
		}
		json.Unmarshal(data, &resp)
		slog.Warn("kucoin v2 request rejected", "id", resp.ID, "reason", resp.Reason)
	}
	return nil, nil
}
