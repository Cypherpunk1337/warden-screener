package kucoin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"warden/exchange-clients/client"
)

var nextID atomic.Int64

var dataMessageMarker = []byte(`"type":"message"`)

type WSError struct {
	Code int
	Msg  string
}

func (e *WSError) Error() string {
	return fmt.Sprintf("kucoin ws error %d: %s", e.Code, e.Msg)
}

func Subscribe(conn *client.WSConn, topic string) error {
	return conn.WriteJSON(subscribeMsg{
		ID:       nextID.Add(1),
		Type:     "subscribe",
		Topic:    topic,
		Response: true,
	})
}

func Unsubscribe(conn *client.WSConn, topic string) error {
	return conn.WriteJSON(subscribeMsg{
		ID:       nextID.Add(1),
		Type:     "unsubscribe",
		Topic:    topic,
		Response: true,
	})
}

func ReadMessage(conn *client.WSConn) ([]byte, error) {
	data, err := conn.ReadMessage()
	if err != nil {
		return nil, err
	}

	if bytes.Contains(data, dataMessageMarker) {
		return data, nil
	}

	var msg struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &msg); err != nil {
		return nil, fmt.Errorf("invalid JSON from websocket: %w", err)
	}

	switch msg.Type {
	case "welcome", "pong", "ack":
		return nil, nil
	case "error":
		var errMsg struct {
			Code int    `json:"code"`
			Data string `json:"data"`
		}
		json.Unmarshal(data, &errMsg)
		return nil, &WSError{Code: errMsg.Code, Msg: errMsg.Data}
	}

	return data, nil
}

func StartHeartbeat(ctx context.Context, conn *client.WSConn) {
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := conn.WriteJSON(pingMsg{
					ID:   nextID.Add(1),
					Type: "ping",
				}); err != nil {
					slog.Warn("heartbeat: ping failed", "error", err)
					return
				}
			}
		}
	}()
}

func DialAndSubscribe(ctx context.Context, endpoint, token string, topics []string) (*client.WSConn, error) {
	url := fmt.Sprintf("%s?token=%s", endpoint, token)
	conn, err := client.DialWS(ctx, url)
	if err != nil {
		return nil, err
	}

	welcomeData, err := conn.ReadMessage()
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("read welcome: %w", err)
	}
	var welcome struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(welcomeData, &welcome); err != nil || welcome.Type != "welcome" {
		conn.Close()
		return nil, fmt.Errorf("unexpected welcome: %s", string(welcomeData))
	}

	StartHeartbeat(ctx, conn)

	for _, topic := range topics {
		if err := Subscribe(conn, topic); err != nil {
			conn.Close()
			return nil, err
		}
	}

	return conn, nil
}

type PublicToken struct {
	Token    string
	Endpoint string
}

func GetPublicToken(ctx context.Context, httpClient *http.Client, baseURL string) (*PublicToken, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/v1/bullet-public", nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request bullet-public: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	data, err := UnwrapResponse(body)
	if err != nil {
		return nil, fmt.Errorf("bullet-public: %w", err)
	}

	var result struct {
		Token           string `json:"token"`
		InstanceServers []struct {
			Endpoint string `json:"endpoint"`
		} `json:"instanceServers"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("parse bullet-public: %w", err)
	}
	if len(result.InstanceServers) == 0 {
		return nil, fmt.Errorf("no instance servers in response")
	}

	return &PublicToken{
		Token:    result.Token,
		Endpoint: result.InstanceServers[0].Endpoint,
	}, nil
}

func UnwrapResponse(raw []byte) (json.RawMessage, error) {
	var resp struct {
		Code string          `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("parse response: %w", err)
	}
	if resp.Code != "200000" {
		return nil, fmt.Errorf("API error code: %s", resp.Code)
	}
	return resp.Data, nil
}

type subscribeMsg struct {
	ID       int64  `json:"id"`
	Type     string `json:"type"`
	Topic    string `json:"topic"`
	Response bool   `json:"response"`
}

type pingMsg struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
}
