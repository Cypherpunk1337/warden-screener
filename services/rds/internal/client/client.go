package client

import (
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"warden/services/rds/internal/message"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10
	maxMessageSize = 65536
	sendBufSize    = 4096
)

type subscription struct {
	ID            string
	Symbol        string
	BaseAsset     string
	BaseAssets    []string
	Filters       []message.Filter
	EventTypes    []string
	Timeframes    []string
	MinAmount     float64
	MinMove       float64
	MaxDistance   float64
	DensityMode   uint8
	DensityFilter *densityFilter
}

func (s subscription) densityPasses(st *message.DensityState) bool {
	if st == nil {
		return false
	}
	if s.DensityFilter != nil {
		return s.DensityFilter.passes(st)
	}
	return s.DensityMode == 0 || st.Modes()&s.DensityMode != 0
}

func (s subscription) densityEntered(eventType string, density *message.DensityRoute) bool {
	return density != nil && eventType == "updated" && density.Prev != nil &&
		s.densityPasses(&density.Now) && !s.densityPasses(density.Prev)
}

type Client struct {
	conn *websocket.Conn
	Send chan []byte

	mu            sync.RWMutex
	subscriptions map[string][]subscription

	closeOnce  sync.Once
	register   func(*Client)
	unregister func(*Client)
}

func New(conn *websocket.Conn, register func(*Client), unregister func(*Client)) *Client {
	return &Client{
		conn:          conn,
		Send:          make(chan []byte, sendBufSize),
		subscriptions: make(map[string][]subscription),
		register:      register,
		unregister:    unregister,
	}
}

func (c *Client) Run() {
	c.register(c)
	go c.writePump()
	c.readPump()
}

func (c *Client) CloseSend() {
	c.closeOnce.Do(func() {
		close(c.Send)
	})
}

func (c *Client) Matches(channel, exchange, marketType, symbol, baseAsset, eventType, timeframe string, amount, move, distance float64, density *message.DensityRoute) bool {
	c.mu.RLock()
	subs, exists := c.subscriptions[channel]
	c.mu.RUnlock()

	if !exists || len(subs) == 0 {
		return false
	}

	for _, sub := range subs {
		if subscriptionMatches(sub, exchange, marketType, symbol, baseAsset, eventType, timeframe, amount, move, distance, density) {
			return true
		}
	}
	return false
}

func (c *Client) MatchingSubscriptionIDs(channel, exchange, marketType, symbol, baseAsset, eventType, timeframe string, amount, move, distance float64, density *message.DensityRoute) ([]string, []string) {
	c.mu.RLock()
	subs, exists := c.subscriptions[channel]
	c.mu.RUnlock()

	if !exists || len(subs) == 0 {
		return nil, nil
	}

	ids := make([]string, 0, len(subs))
	var entered []string
	for _, sub := range subs {
		if subscriptionMatches(sub, exchange, marketType, symbol, baseAsset, eventType, timeframe, amount, move, distance, density) {
			ids = append(ids, sub.ID)
			if sub.densityEntered(eventType, density) {
				entered = append(entered, sub.ID)
			}
		}
	}
	return ids, entered
}

func subscriptionMatches(sub subscription, exchange, marketType, symbol, baseAsset, eventType, timeframe string, amount, move, distance float64, density *message.DensityRoute) bool {
	if density != nil && !sub.densityPasses(&density.Now) && !sub.densityPasses(density.Prev) {
		return false
	}
	if sub.MaxDistance > 0 && distance >= 0 && distance > sub.MaxDistance {
		return false
	}
	if sub.MinAmount > 0 && amount < sub.MinAmount {
		return false
	}
	if sub.MinMove > 0 && move < sub.MinMove {
		return false
	}

	if len(sub.EventTypes) > 0 && eventType != "" && !sub.densityEntered(eventType, density) {
		matched := false
		for _, et := range sub.EventTypes {
			if et == eventType {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}

	if len(sub.Timeframes) > 0 && timeframe != "" {
		matched := false
		for _, tf := range sub.Timeframes {
			if tf == timeframe {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}

	if sub.Symbol != "" && sub.Symbol != symbol {
		return false
	}

	if sub.BaseAsset != "" && sub.BaseAsset != baseAsset {
		return false
	}

	if len(sub.BaseAssets) > 0 {
		matched := false
		for _, ba := range sub.BaseAssets {
			if ba == baseAsset {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}

	if len(sub.Filters) > 0 {
		for _, f := range sub.Filters {
			if f.Exchange == exchange && f.MarketType == marketType {
				return true
			}
		}
		return false
	}

	return true
}

func (c *Client) readPump() {
	defer func() {
		c.unregister(c)
		c.conn.Close()
	}()

	c.conn.SetReadLimit(maxMessageSize)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, data, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
				slog.Error("ws read error", "error", err)
			} else {
				slog.Info("ws read closed", "error", err)
			}
			return
		}

		var msg message.Inbound
		if err := json.Unmarshal(data, &msg); err != nil {
			slog.Warn("invalid message", "error", err)
			continue
		}

		switch msg.Type {
		case "subscribe":
			if msg.Channel == "" {
				continue
			}
			newSub := subscription{
				ID:            msg.SubscriptionID,
				Symbol:        msg.Symbol,
				BaseAsset:     msg.BaseAsset,
				BaseAssets:    msg.BaseAssets,
				Filters:       msg.Filters,
				EventTypes:    msg.EventTypes,
				Timeframes:    msg.Timeframes,
				MinAmount:     msg.MinAmount,
				MinMove:       msg.MinMove,
				MaxDistance:   msg.MaxDistance,
				DensityMode:   message.DensityModeMask(msg.Mode),
				DensityFilter: newDensityFilter(message.DensityModeMask(msg.Mode), msg.DensityFilter),
			}
			c.mu.Lock()
			existing := c.subscriptions[msg.Channel]
			if newSub.ID != "" {
				replaced := false
				for i, s := range existing {
					if s.ID == newSub.ID {
						existing[i] = newSub
						replaced = true
						break
					}
				}
				if !replaced {
					existing = append(existing, newSub)
				}
			} else {
				existing = []subscription{newSub}
			}
			c.subscriptions[msg.Channel] = existing
			c.mu.Unlock()
			slog.Debug("client subscribed", "channel", msg.Channel, "subscription_id", msg.SubscriptionID, "symbol", msg.Symbol, "base_asset", msg.BaseAsset, "base_assets", len(msg.BaseAssets), "filters", len(msg.Filters), "min_amount", msg.MinAmount)

		case "unsubscribe":
			if msg.Channel == "" {
				continue
			}
			c.mu.Lock()
			if msg.SubscriptionID != "" {
				existing := c.subscriptions[msg.Channel]
				next := existing[:0]
				for _, s := range existing {
					if s.ID != msg.SubscriptionID {
						next = append(next, s)
					}
				}
				if len(next) == 0 {
					delete(c.subscriptions, msg.Channel)
				} else {
					c.subscriptions[msg.Channel] = next
				}
			} else {
				delete(c.subscriptions, msg.Channel)
			}
			c.mu.Unlock()
			slog.Debug("client unsubscribed", "channel", msg.Channel, "subscription_id", msg.SubscriptionID)
		}
	}
}

func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case msg, ok := <-c.Send:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, nil)
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				slog.Warn("ws write failed", "error", err)
				return
			}

		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				slog.Warn("ws ping failed", "error", err)
				return
			}
		}
	}
}
