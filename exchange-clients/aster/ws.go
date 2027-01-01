package aster

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sync/atomic"

	"warden/exchange-clients/client"
)

var nextID atomic.Int64

type WSError struct {
	Code int
	Msg  string
}

func (e *WSError) Error() string {
	return fmt.Sprintf("aster ws error %d: %s", e.Code, e.Msg)
}

func Subscribe(conn *client.WSConn, params []string) error {
	return conn.WriteJSON(subscribeMsg{
		Method: "SUBSCRIBE",
		Params: params,
		ID:     nextID.Add(1),
	})
}

func Unsubscribe(conn *client.WSConn, params []string) error {
	return conn.WriteJSON(subscribeMsg{
		Method: "UNSUBSCRIBE",
		Params: params,
		ID:     nextID.Add(1),
	})
}

var (
	codeMarker   = []byte(`"code"`)
	resultMarker = []byte(`"result"`)
)

func ReadMessage(conn *client.WSConn) ([]byte, error) {
	data, err := conn.ReadMessage()
	if err != nil {
		return nil, err
	}

	if bytes.Contains(data, resultMarker) {
		return nil, nil
	}
	if !bytes.Contains(data, codeMarker) {
		return data, nil
	}

	var errMsg struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.Unmarshal(data, &errMsg); err != nil {
		return nil, fmt.Errorf("invalid JSON from websocket: %w", err)
	}
	if errMsg.Code != 0 {
		return nil, &WSError{Code: errMsg.Code, Msg: errMsg.Msg}
	}

	return data, nil
}

type subscribeMsg struct {
	Method string   `json:"method"`
	Params []string `json:"params"`
	ID     int64    `json:"id"`
}

func DialAndSubscribe(ctx context.Context, baseURL string, params []string) (*client.WSConn, error) {
	conn, err := client.DialWS(ctx, baseURL)
	if err != nil {
		return nil, err
	}
	if err := Subscribe(conn, params); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}
