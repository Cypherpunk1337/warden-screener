package bitget

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"time"

	"warden/exchange-clients/client"
)

type Arg struct {
	InstType string `json:"instType"`
	Channel  string `json:"channel"`
	InstId   string `json:"instId"`
}

type WSError struct {
	Code int
	Msg  string
}

func (e *WSError) Error() string {
	return fmt.Sprintf("bitget ws error %d: %s", e.Code, e.Msg)
}

func Subscribe(conn *client.WSConn, args []Arg) error {
	return conn.WriteJSON(wsRequest{
		Op:   "subscribe",
		Args: args,
	})
}

func Unsubscribe(conn *client.WSConn, args []Arg) error {
	return conn.WriteJSON(wsRequest{
		Op:   "unsubscribe",
		Args: args,
	})
}

var (
	eventMarker = []byte(`"event"`)
	codeMarker  = []byte(`"code"`)
)

func ReadMessage(conn *client.WSConn) ([]byte, error) {
	data, err := conn.ReadMessage()
	if err != nil {
		return nil, err
	}

	if string(data) == "pong" {
		return nil, nil
	}

	if !bytes.Contains(data, eventMarker) && !bytes.Contains(data, codeMarker) {
		return data, nil
	}

	var resp struct {
		Event string `json:"event"`
		Code  int    `json:"code"`
		Msg   string `json:"msg"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("invalid JSON from websocket: %w", err)
	}
	if resp.Event == "subscribe" || resp.Event == "unsubscribe" {
		return nil, nil
	}
	if resp.Event == "error" || (resp.Code != 0 && resp.Msg != "") {
		slog.Warn("bitget ws subscription rejected, ignoring", "code", resp.Code, "msg", resp.Msg)
		return nil, nil
	}

	return data, nil
}

func StartHeartbeat(ctx context.Context, conn *client.WSConn) {
	go func() {
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := conn.WriteText([]byte("ping")); err != nil {
					slog.Warn("heartbeat: ping failed", "error", err)
					return
				}
			}
		}
	}()
}

const (
	subscribeInterval = 200 * time.Millisecond
	subscribeMaxBytes = 4096
)

func SubscribePaced(ctx context.Context, conn *client.WSConn, args []Arg) error {
	for start := 0; start < len(args); {
		size := len(`{"op":"subscribe","args":[]}`)
		end := start
		for end < len(args) {
			argSize := len(`{"instType":"","channel":"","instId":""},`) + len(args[end].InstType) + len(args[end].Channel) + len(args[end].InstId)
			if end > start && size+argSize > subscribeMaxBytes {
				break
			}
			size += argSize
			end++
		}
		if err := Subscribe(conn, args[start:end]); err != nil {
			return err
		}
		start = end
		if start < len(args) {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(subscribeInterval):
			}
		}
	}
	return nil
}

func DialAndSubscribe(ctx context.Context, wsURL string, args []Arg) (*client.WSConn, error) {
	return DialAndSubscribeVia(ctx, wsURL, nil, args)
}

func DialAndSubscribeVia(ctx context.Context, wsURL string, proxy *url.URL, args []Arg) (*client.WSConn, error) {
	conn, err := client.DialWSVia(ctx, wsURL, proxy)
	if err != nil {
		return nil, err
	}
	StartHeartbeat(ctx, conn)
	if len(args) > 0 {
		go func() {
			if err := SubscribePaced(ctx, conn, args); err != nil && ctx.Err() == nil {
				slog.Warn("bitget ws subscribe failed, closing connection", "error", err)
				conn.Close()
			}
		}()
	}
	return conn, nil
}

type wsRequest struct {
	Op   string `json:"op"`
	Args []Arg  `json:"args"`
}
