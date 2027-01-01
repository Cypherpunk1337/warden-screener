package bybit

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"warden/exchange-clients/client"
)

var nextID atomic.Int64

type WSError struct {
	RetCode int
	RetMsg  string
}

func (e *WSError) Error() string {
	return fmt.Sprintf("bybit ws error %d: %s", e.RetCode, e.RetMsg)
}

func Subscribe(conn *client.WSConn, args []string) error {
	return conn.WriteJSON(wsMsg{
		ReqID: fmt.Sprintf("%d", nextID.Add(1)),
		Op:    "subscribe",
		Args:  args,
	})
}

func Unsubscribe(conn *client.WSConn, args []string) error {
	return conn.WriteJSON(wsMsg{
		ReqID: fmt.Sprintf("%d", nextID.Add(1)),
		Op:    "unsubscribe",
		Args:  args,
	})
}

var (
	opMarker      = []byte(`"op"`)
	retCodeMarker = []byte(`"retCode"`)
)

func ReadMessage(conn *client.WSConn) ([]byte, error) {
	data, err := conn.ReadMessage()
	if err != nil {
		return nil, err
	}

	if !bytes.Contains(data, opMarker) && !bytes.Contains(data, retCodeMarker) {
		return data, nil
	}

	var resp struct {
		Op      string `json:"op"`
		Success *bool  `json:"success"`
		SubMsg  string `json:"ret_msg"`
		RetCode int    `json:"retCode"`
		RetMsg  string `json:"retMsg"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("invalid JSON from websocket: %w", err)
	}
	if resp.Op == "subscribe" || resp.Op == "unsubscribe" {
		if resp.Success != nil && !*resp.Success {
			slog.Warn("bybit ws subscription rejected, ignoring", "op", resp.Op, "msg", resp.SubMsg)
		}
		return nil, nil
	}
	if resp.Op == "pong" {
		return nil, nil
	}
	if resp.RetCode != 0 && resp.RetMsg != "" {
		return nil, &WSError{RetCode: resp.RetCode, RetMsg: resp.RetMsg}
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
				if err := conn.WriteJSON(wsMsg{
					ReqID: fmt.Sprintf("%d", nextID.Add(1)),
					Op:    "ping",
				}); err != nil {
					slog.Warn("heartbeat: ping failed", "error", err)
					return
				}
			}
		}
	}()
}

func DialAndSubscribe(ctx context.Context, url string, args []string) (*client.WSConn, error) {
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
	ReqID string   `json:"req_id"`
	Op    string   `json:"op"`
	Args  []string `json:"args,omitempty"`
}
