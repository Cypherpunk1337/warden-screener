package hl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type WSHandlers struct {
	OnTwapStates  func(payload WsTwapStatesPayload)
	OnSliceFills  func(payload WsUserTwapSliceFillsPayload)
	OnTwapHistory func(payload WsUserTwapHistoryPayload)
}

type WSPool struct {
	url            string
	conns          []*wsConn
	handlers       WSHandlers
	mu             sync.Mutex
	userToConn     map[string]int
	initialBackoff time.Duration
}

func NewWSPool(parent context.Context, wsURL string, proxies []string, handlers WSHandlers, initialBackoff time.Duration) *WSPool {
	p := &WSPool{
		url:            wsURL,
		handlers:       handlers,
		userToConn:     make(map[string]int),
		initialBackoff: initialBackoff,
	}
	if len(proxies) == 0 {
		proxies = []string{""}
	}
	p.conns = make([]*wsConn, len(proxies))
	for i, proxy := range proxies {
		ctx, cancel := context.WithCancel(parent)
		c := &wsConn{
			idx:      i,
			pool:     p,
			proxyURL: proxy,
			ctx:      ctx,
			cancel:   cancel,
			users:    make(map[string]bool),
		}
		p.conns[i] = c
		go c.run()
	}
	return p
}

func (p *WSPool) Subscribe(user string) error {
	p.mu.Lock()
	if _, ok := p.userToConn[user]; ok {
		p.mu.Unlock()
		return nil
	}
	idx := p.leastBusyIdx()
	if idx < 0 {
		p.mu.Unlock()
		return fmt.Errorf("no available ws connection")
	}
	p.userToConn[user] = idx
	c := p.conns[idx]
	p.mu.Unlock()
	c.addUser(user)
	return nil
}

func (p *WSPool) Unsubscribe(user string) {
	p.mu.Lock()
	idx, ok := p.userToConn[user]
	if !ok {
		p.mu.Unlock()
		return
	}
	delete(p.userToConn, user)
	c := p.conns[idx]
	p.mu.Unlock()
	c.removeUser(user)
}

func (p *WSPool) Close() {
	for _, c := range p.conns {
		c.cancel()
	}
}

func (p *WSPool) leastBusyIdx() int {
	best := -1
	bestN := -1
	for i, c := range p.conns {
		c.mu.Lock()
		n := len(c.users)
		c.mu.Unlock()
		if best == -1 || n < bestN {
			best = i
			bestN = n
		}
	}
	return best
}

type wsConn struct {
	idx      int
	pool     *WSPool
	proxyURL string
	ctx      context.Context
	cancel   context.CancelFunc

	mu    sync.Mutex
	conn  *websocket.Conn
	users map[string]bool
}

func (c *wsConn) proxyLabel() string {
	if c.proxyURL == "" {
		return "direct"
	}
	u, err := url.Parse(c.proxyURL)
	if err != nil {
		return "invalid"
	}
	return u.Host
}

func (c *wsConn) run() {
	backoff := c.pool.initialBackoff
	for {
		if c.ctx.Err() != nil {
			return
		}
		if err := c.connect(); err != nil {
			slog.Warn("ws connect failed", "proxy", c.proxyLabel(), "err", err)
			select {
			case <-c.ctx.Done():
				return
			case <-time.After(backoff):
			}
			backoff *= 2
			if backoff > 30*time.Second {
				backoff = 30 * time.Second
			}
			continue
		}
		backoff = c.pool.initialBackoff
		slog.Info("ws connected", "proxy", c.proxyLabel())
		c.flushPendingSubs()
		c.readLoop()
	}
}

func (c *wsConn) connect() error {
	dialer := &websocket.Dialer{HandshakeTimeout: 30 * time.Second}
	if c.proxyURL != "" {
		u, err := url.Parse(c.proxyURL)
		if err != nil {
			return errors.New("proxy has an invalid address")
		}
		dialer.Proxy = http.ProxyURL(u)
	}
	conn, _, err := dialer.DialContext(c.ctx, c.pool.url, nil)
	if err != nil {
		return err
	}
	conn.SetReadLimit(8 << 20)
	conn.SetPongHandler(func(string) error {
		_ = conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		return nil
	})
	c.mu.Lock()
	c.conn = conn
	for u := range c.users {
		c.users[u] = false
	}
	c.mu.Unlock()
	go c.pingLoop()
	return nil
}

func (c *wsConn) pingLoop() {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-ticker.C:
			c.mu.Lock()
			err := c.writeJSONLocked(map[string]string{"method": "ping"})
			c.mu.Unlock()
			if err != nil {
				return
			}
		}
	}
}

func (c *wsConn) readLoop() {
	c.mu.Lock()
	conn := c.conn
	c.mu.Unlock()
	if conn == nil {
		return
	}
	_ = conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	for {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			if c.ctx.Err() == nil {
				slog.Warn("ws read error", "proxy", c.proxyLabel(), "err", err)
			}
			c.mu.Lock()
			if c.conn != nil {
				_ = c.conn.Close()
				c.conn = nil
			}
			c.mu.Unlock()
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		c.dispatch(msg)
	}
}

func (c *wsConn) dispatch(msg []byte) {
	var env WsEnvelope
	if err := json.Unmarshal(msg, &env); err != nil {
		slog.Warn("ws envelope parse failed", "raw", string(msg))
		return
	}
	switch env.Channel {
	case "twapStates":
		var payload WsTwapStatesPayload
		if err := json.Unmarshal(env.Data, &payload); err != nil {
			slog.Warn("ws twapStates parse failed", "err", err, "raw", string(env.Data))
			return
		}
		if c.pool.handlers.OnTwapStates != nil {
			c.pool.handlers.OnTwapStates(payload)
		}
	case "userTwapSliceFills":
		var payload WsUserTwapSliceFillsPayload
		if err := json.Unmarshal(env.Data, &payload); err != nil {
			slog.Warn("ws userTwapSliceFills parse failed", "err", err, "raw", string(env.Data))
			return
		}
		if c.pool.handlers.OnSliceFills != nil {
			c.pool.handlers.OnSliceFills(payload)
		}
	case "userTwapHistory":
		var payload WsUserTwapHistoryPayload
		if err := json.Unmarshal(env.Data, &payload); err != nil {
			slog.Warn("ws userTwapHistory parse failed", "err", err, "raw", string(env.Data))
			return
		}
		if c.pool.handlers.OnTwapHistory != nil {
			c.pool.handlers.OnTwapHistory(payload)
		}
	case "subscriptionResponse", "pong":
	case "error":
		slog.Warn("ws error frame", "data", string(env.Data))
	default:
		slog.Warn("ws unknown channel", "channel", env.Channel, "raw", string(env.Data))
	}
}

func (c *wsConn) writeJSONLocked(v any) error {
	conn := c.conn
	if conn == nil {
		return fmt.Errorf("ws not connected")
	}
	_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return conn.WriteJSON(v)
}

func userSubscriptionDefs(user string) []subscriptionDef {
	return []subscriptionDef{
		{Type: "twapStates", User: user, Dex: ""},
		{Type: "userTwapSliceFills", User: user},
		{Type: "userTwapHistory", User: user},
	}
}

func (c *wsConn) addUser(user string) {
	c.mu.Lock()
	if _, ok := c.users[user]; ok {
		c.mu.Unlock()
		return
	}
	c.users[user] = false
	if c.conn == nil {
		c.mu.Unlock()
		return
	}
	for _, s := range userSubscriptionDefs(user) {
		if err := c.writeJSONLocked(subscribeMsg{Method: "subscribe", Subscription: s}); err != nil {
			c.mu.Unlock()
			return
		}
	}
	c.users[user] = true
	c.mu.Unlock()
}

func (c *wsConn) removeUser(user string) {
	c.mu.Lock()
	subscribed, ok := c.users[user]
	if !ok {
		c.mu.Unlock()
		return
	}
	delete(c.users, user)
	if !subscribed || c.conn == nil {
		c.mu.Unlock()
		return
	}
	for _, s := range userSubscriptionDefs(user) {
		if err := c.writeJSONLocked(subscribeMsg{Method: "unsubscribe", Subscription: s}); err != nil {
			break
		}
	}
	c.mu.Unlock()
}

func (c *wsConn) flushPendingSubs() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return
	}
	for user, subscribed := range c.users {
		if subscribed {
			continue
		}
		failed := false
		for _, s := range userSubscriptionDefs(user) {
			if err := c.writeJSONLocked(subscribeMsg{Method: "subscribe", Subscription: s}); err != nil {
				slog.Warn("ws resubscribe failed", "user", user, "err", err)
				failed = true
				break
			}
		}
		if !failed {
			c.users[user] = true
		}
	}
}
