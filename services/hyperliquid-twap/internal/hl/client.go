package hl

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

type PerpUniverseEntry struct {
	Name string `json:"name"`
}

type PerpMeta struct {
	Universe []PerpUniverseEntry `json:"universe"`
}

type SpotPair struct {
	Name   string `json:"name"`
	Tokens []int  `json:"tokens"`
}

type SpotToken struct {
	Index int    `json:"index"`
	Name  string `json:"name"`
}

type SpotMeta struct {
	Universe []SpotPair  `json:"universe"`
	Tokens   []SpotToken `json:"tokens"`
}

type Fill struct {
	Coin          string `json:"coin"`
	Px            string `json:"px"`
	Sz            string `json:"sz"`
	Side          string `json:"side"`
	Time          int64  `json:"time"`
	StartPosition string `json:"startPosition"`
	Dir           string `json:"dir"`
	ClosedPnl     string `json:"closedPnl"`
	Hash          string `json:"hash"`
	Oid           int64  `json:"oid"`
	Crossed       bool   `json:"crossed"`
	Fee           string `json:"fee"`
	Tid           int64  `json:"tid"`
	FeeToken      string `json:"feeToken"`
}

type SliceFill struct {
	Fill   Fill  `json:"fill"`
	TwapID int64 `json:"twapId"`
}

type TwapState struct {
	Coin        string `json:"coin"`
	User        string `json:"user"`
	Side        string `json:"side"`
	Sz          string `json:"sz"`
	ExecutedSz  string `json:"executedSz"`
	ExecutedNtl string `json:"executedNtl"`
	Minutes     int    `json:"minutes"`
	ReduceOnly  bool   `json:"reduceOnly"`
	Randomize   bool   `json:"randomize"`
	Timestamp   int64  `json:"timestamp"`
}

type TwapStatus struct {
	Status      string `json:"status"`
	Description string `json:"description"`
}

type TwapHistoryEntry struct {
	State  TwapState  `json:"state"`
	Status TwapStatus `json:"status"`
	Time   int64      `json:"time"`
}

type proxyEntry struct {
	client       *http.Client
	mu           sync.Mutex
	cooldownTill time.Time
	label        string
}

type Client struct {
	baseURL     string
	pool        []*proxyEntry
	counter     atomic.Uint64
	cooldownDur time.Duration
}

func NewClient(baseURL string, timeout time.Duration, proxies []string, cooldown time.Duration) (*Client, error) {
	c := &Client{baseURL: baseURL, cooldownDur: cooldown}
	if len(proxies) == 0 {
		c.pool = []*proxyEntry{{
			client: &http.Client{Timeout: timeout},
			label:  "direct",
		}}
		return c, nil
	}
	for i, raw := range proxies {
		u, err := url.Parse(raw)
		if err != nil {
			return nil, fmt.Errorf("proxy %d has an invalid address", i+1)
		}
		tr := &http.Transport{
			Proxy:               http.ProxyURL(u),
			MaxIdleConns:        4,
			MaxIdleConnsPerHost: 2,
			IdleConnTimeout:     90 * time.Second,
		}
		c.pool = append(c.pool, &proxyEntry{
			client: &http.Client{Timeout: timeout, Transport: tr},
			label:  u.Host,
		})
	}
	return c, nil
}

func (c *Client) selectProxy() *proxyEntry {
	n := len(c.pool)
	start := int(c.counter.Add(1) % uint64(n))
	now := time.Now()
	for i := 0; i < n; i++ {
		idx := (start + i) % n
		p := c.pool[idx]
		p.mu.Lock()
		ready := now.After(p.cooldownTill)
		p.mu.Unlock()
		if ready {
			return p
		}
	}
	return c.pool[start]
}

func (p *proxyEntry) markCooldown(until time.Time) {
	p.mu.Lock()
	if until.After(p.cooldownTill) {
		p.cooldownTill = until
	}
	p.mu.Unlock()
}

func (c *Client) FetchPerpMeta(ctx context.Context) (PerpMeta, error) {
	var out PerpMeta
	err := c.post(ctx, map[string]string{"type": "meta"}, &out)
	return out, err
}

func (c *Client) FetchSpotMeta(ctx context.Context) (SpotMeta, error) {
	var out SpotMeta
	err := c.post(ctx, map[string]string{"type": "spotMeta"}, &out)
	return out, err
}

func (c *Client) FetchAllMids(ctx context.Context) (map[string]float64, error) {
	var raw map[string]string
	if err := c.post(ctx, map[string]string{"type": "allMids"}, &raw); err != nil {
		return nil, err
	}
	out := make(map[string]float64, len(raw))
	for k, v := range raw {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			continue
		}
		out[k] = f
	}
	return out, nil
}

func (c *Client) FetchSliceFills(ctx context.Context, user string, startMs, endMs int64) ([]SliceFill, error) {
	var out []SliceFill
	err := c.post(ctx, map[string]any{
		"type":      "userTwapSliceFillsByTime",
		"user":      user,
		"startTime": startMs,
		"endTime":   endMs,
	}, &out)
	return out, err
}

func (c *Client) FetchTwapHistory(ctx context.Context, user string) ([]TwapHistoryEntry, error) {
	var out []TwapHistoryEntry
	err := c.post(ctx, map[string]string{"type": "twapHistory", "user": user}, &out)
	return out, err
}

type ClearinghouseAssetPosition struct {
	Position struct {
		Coin          string `json:"coin"`
		Szi           string `json:"szi"`
		EntryPx       string `json:"entryPx"`
		UnrealizedPnl string `json:"unrealizedPnl"`
		PositionValue string `json:"positionValue"`
	} `json:"position"`
}

type ClearinghouseState struct {
	AssetPositions []ClearinghouseAssetPosition `json:"assetPositions"`
}

func (c *Client) FetchClearinghouseState(ctx context.Context, user string) (ClearinghouseState, error) {
	var out ClearinghouseState
	err := c.post(ctx, map[string]string{"type": "clearinghouseState", "user": user}, &out)
	return out, err
}

const (
	initialBackoff = 500 * time.Millisecond
	maxBackoff     = 2 * time.Minute
)

func (c *Client) post(ctx context.Context, body any, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}

	backoff := initialBackoff
	attempt := 0
	for {
		p := c.selectProxy()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/info", bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := p.client.Do(req)
		if err != nil {
			return err
		}
		if resp.StatusCode == http.StatusOK {
			defer resp.Body.Close()
			return json.NewDecoder(resp.Body).Decode(out)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusTooManyRequests {
			return fmt.Errorf("hl info: status %d via %s", resp.StatusCode, p.label)
		}
		p.markCooldown(time.Now().Add(c.cooldownDur))
		attempt++
		slog.Warn("hl info rate-limited, retrying", "attempt", attempt, "wait", backoff, "via", p.label)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
		}
		backoff *= 2
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}
}
