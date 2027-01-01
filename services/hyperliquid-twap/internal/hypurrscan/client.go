package hypurrscan

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
)

type TwapInner struct {
	A int    `json:"a"`
	B bool   `json:"b"`
	S string `json:"s"`
	R bool   `json:"r"`
	M int    `json:"m"`
	T bool   `json:"t"`
}

type TwapAction struct {
	Type string    `json:"type"`
	Twap TwapInner `json:"twap"`
}

type Twap struct {
	Time   int64      `json:"time"`
	User   string     `json:"user"`
	Action TwapAction `json:"action"`
	Block  int64      `json:"block"`
	Hash   string     `json:"hash"`
	Error  *string    `json:"error"`
	Ended  string     `json:"ended,omitempty"`
}

func (t *Twap) IsLive(nowMs int64) bool {
	if t.Error != nil && *t.Error != "" {
		return false
	}
	if t.Ended != "" {
		return false
	}
	endMs := t.Time + int64(t.Action.Twap.M)*60_000
	return endMs > nowMs
}

func (t *Twap) Side() string {
	if t.Action.Twap.B {
		return "B"
	}
	return "A"
}

func (t *Twap) SideJSON() string {
	if t.Action.Twap.B {
		return "buy"
	}
	return "sell"
}

func (t *Twap) SizeFloat() (float64, error) {
	return strconv.ParseFloat(t.Action.Twap.S, 64)
}

type Client struct {
	httpClient *http.Client
	baseURL    string
}

func NewClient(baseURL string, httpClient *http.Client) *Client {
	return &Client{httpClient: httpClient, baseURL: baseURL}
}

func (c *Client) FetchAll(ctx context.Context) ([]Twap, error) {
	return c.fetch(ctx, "/twap/*")
}

func (c *Client) FetchByAddress(ctx context.Context, address string) ([]Twap, error) {
	return c.fetch(ctx, "/twap/"+address)
}

func (c *Client) fetch(ctx context.Context, path string) ([]Twap, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("hypurrscan %s: status %d", path, resp.StatusCode)
	}
	var out []Twap
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}
