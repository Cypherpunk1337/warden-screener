package gate

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"warden/exchange-clients/client"
)

var nextID atomic.Int64

type WSError struct {
	Code int
	Msg  string
}

func (e *WSError) Error() string {
	return fmt.Sprintf("gate ws error %d: %s", e.Code, e.Msg)
}

func Subscribe(conn *client.WSConn, channel string, payload []string) error {
	return conn.WriteJSON(subscribeMsg{
		Time:    time.Now().Unix(),
		ID:      nextID.Add(1),
		Channel: channel,
		Event:   "subscribe",
		Payload: payload,
	})
}

func Unsubscribe(conn *client.WSConn, channel string, payload []string) error {
	return conn.WriteJSON(subscribeMsg{
		Time:    time.Now().Unix(),
		ID:      nextID.Add(1),
		Channel: channel,
		Event:   "unsubscribe",
		Payload: payload,
	})
}

var (
	errorMarker     = []byte(`"error"`)
	subscribeMarker = []byte(`subscribe`)
	pongMarker      = []byte(`pong`)
)

func ReadMessage(conn *client.WSConn) ([]byte, error) {
	data, err := conn.ReadMessage()
	if err != nil {
		return nil, err
	}

	if !bytes.Contains(data, errorMarker) && !bytes.Contains(data, subscribeMarker) && !bytes.Contains(data, pongMarker) {
		return data, nil
	}

	var resp struct {
		Channel string `json:"channel"`
		Event   string `json:"event"`
		Error   *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("invalid JSON from websocket: %w", err)
	}

	if resp.Error != nil {
		return nil, &WSError{Code: resp.Error.Code, Msg: resp.Error.Message}
	}

	if strings.HasSuffix(resp.Channel, ".pong") {
		return nil, nil
	}
	if resp.Event == "subscribe" || resp.Event == "unsubscribe" {
		return nil, nil
	}

	return data, nil
}

func StartHeartbeat(ctx context.Context, conn *client.WSConn, prefix string) {
	go func() {
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := conn.WriteJSON(pingMsg{
					Time:    time.Now().Unix(),
					Channel: prefix + ".ping",
				}); err != nil {
					slog.Warn("heartbeat: ping failed", "error", err)
					return
				}
			}
		}
	}()
}

func DialAndSubscribe(ctx context.Context, url, channel string, payload []string, prefix string) (*client.WSConn, error) {
	conn, err := client.DialWS(ctx, url)
	if err != nil {
		return nil, err
	}
	StartHeartbeat(ctx, conn, prefix)
	if len(payload) > 0 {
		if err := Subscribe(conn, channel, payload); err != nil {
			conn.Close()
			return nil, err
		}
	}
	return conn, nil
}

type subscribeMsg struct {
	Time    int64    `json:"time"`
	ID      int64    `json:"id"`
	Channel string   `json:"channel"`
	Event   string   `json:"event"`
	Payload []string `json:"payload"`
}

type pingMsg struct {
	Time    int64  `json:"time"`
	Channel string `json:"channel"`
}
