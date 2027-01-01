package okx

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"warden/exchange-clients/client"
)

type SubArg struct {
	Channel string `json:"channel"`
	InstId  string `json:"instId"`
}

type WSError struct {
	Code string
	Msg  string
}

func (e *WSError) Error() string {
	return fmt.Sprintf("okx ws error %s: %s", e.Code, e.Msg)
}

func Subscribe(conn *client.WSConn, args []SubArg) error {
	return conn.WriteJSON(wsMsg{Op: "subscribe", Args: args})
}

func Unsubscribe(conn *client.WSConn, args []SubArg) error {
	return conn.WriteJSON(wsMsg{Op: "unsubscribe", Args: args})
}

var eventMarker = []byte(`"event"`)

func ReadMessage(conn *client.WSConn) ([]byte, error) {
	data, err := conn.ReadMessage()
	if err != nil {
		return nil, err
	}

	if len(data) == 4 && string(data) == "pong" {
		return nil, nil
	}

	if !bytes.Contains(data, eventMarker) {
		return data, nil
	}

	var resp struct {
		Event string `json:"event"`
		Code  string `json:"code"`
		Msg   string `json:"msg"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("invalid JSON from websocket: %w", err)
	}
	if resp.Event == "error" {
		slog.Warn("okx ws subscription rejected, ignoring", "code", resp.Code, "msg", resp.Msg)
		return nil, nil
	}
	if resp.Event == "subscribe" || resp.Event == "unsubscribe" || resp.Event == "login" || resp.Event == "channel-conn-count" || resp.Event == "channel-conn-count-error" {
		return nil, nil
	}

	return data, nil
}

func StartHeartbeat(ctx context.Context, conn *client.WSConn) {
	go func() {
		ticker := time.NewTicker(20 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := conn.WriteText([]byte("ping")); err != nil {
					slog.Warn("okx heartbeat: ping failed", "error", err)
					return
				}
			}
		}
	}()
}

func DialAndSubscribe(ctx context.Context, url string, args []SubArg) (*client.WSConn, error) {
	conn, err := client.DialWS(ctx, url)
	if err != nil {
		return nil, err
	}
	StartHeartbeat(ctx, conn)
	if len(args) > 0 {
		if err := Subscribe(conn, args); err != nil {
			conn.Close()
			return nil, err
		}
	}
	return conn, nil
}

type wsMsg struct {
	Op   string   `json:"op"`
	Args []SubArg `json:"args,omitempty"`
}
