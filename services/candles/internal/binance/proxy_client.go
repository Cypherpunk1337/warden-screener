package binance

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type proxyEntry struct {
	client       *http.Client
	mu           sync.Mutex
	cooldownTill time.Time
	nextAt       time.Time
	label        string
}

type ProxyClient struct {
	pool     []*proxyEntry
	counter  atomic.Uint64
	interval time.Duration
}

func NewProxyClient(timeout, interval time.Duration, proxies []string) (*ProxyClient, error) {
	c := &ProxyClient{interval: interval}
	if len(proxies) == 0 {
		c.pool = []*proxyEntry{{
			client: &http.Client{Timeout: timeout},
			label:  "direct",
		}}
		return c, nil
	}
	for i, raw := range proxies {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil {
			return nil, fmt.Errorf("proxy %d has an invalid address", i+1)
		}
		tr := &http.Transport{
			Proxy:               http.ProxyURL(u),
			MaxIdleConns:        64,
			MaxIdleConnsPerHost: 32,
			MaxConnsPerHost:     32,
			IdleConnTimeout:     120 * time.Second,
			ForceAttemptHTTP2:   true,
		}
		c.pool = append(c.pool, &proxyEntry{
			client: &http.Client{Timeout: timeout, Transport: tr},
			label:  u.Host,
		})
	}
	if len(c.pool) == 0 {
		return nil, fmt.Errorf("no usable proxies")
	}
	return c, nil
}

func (c *ProxyClient) PoolSize() int {
	return len(c.pool)
}

type ProxyEntry = proxyEntry

type Response struct {
	Status  int
	Body    []byte
	Headers http.Header
	Label   string
}

func (c *ProxyClient) Get(ctx context.Context, fullURL string) (*Response, *ProxyEntry, error) {
	p, err := c.acquire(ctx, 0)
	if err != nil {
		return nil, p, err
	}
	res, p, err := c.doGetVia(ctx, p, fullURL)
	if err != nil {
		return nil, p, err
	}
	return &Response{Status: res.status, Body: res.body, Headers: res.headers, Label: res.label}, p, nil
}

func (p *proxyEntry) MarkCooldown(until time.Time) {
	p.markCooldown(until)
}

func (p *proxyEntry) Label() string {
	return p.label
}

func (p *proxyEntry) availableAt() time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.nextAt.After(p.cooldownTill) {
		return p.nextAt
	}
	return p.cooldownTill
}

func (p *proxyEntry) reserve(now time.Time, interval time.Duration) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cooldownTill.After(now) || p.nextAt.After(now) {
		return false
	}
	p.nextAt = now.Add(interval)
	return true
}

func (c *ProxyClient) acquire(ctx context.Context, maxWait time.Duration) (*proxyEntry, error) {
	started := time.Now()
	for {
		n := len(c.pool)
		start := int(c.counter.Add(1) % uint64(n))
		now := time.Now()
		next := c.pool[start]
		nextAt := next.availableAt()
		for i := 0; i < n; i++ {
			p := c.pool[(start+i)%n]
			if p.reserve(now, c.interval) {
				return p, nil
			}
			if at := p.availableAt(); at.Before(nextAt) {
				next, nextAt = p, at
			}
		}
		if maxWait > 0 && nextAt.Sub(started) > maxWait {
			return next, ErrRateLimited
		}
		timer := time.NewTimer(max(time.Until(nextAt), time.Millisecond))
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return next, ctx.Err()
		}
	}
}

func (c *ProxyClient) selectProxy() *proxyEntry {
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

type httpResult struct {
	status  int
	body    []byte
	headers http.Header
	label   string
}

func (c *ProxyClient) doGetVia(ctx context.Context, p *proxyEntry, fullURL string) (*httpResult, *proxyEntry, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
	if err != nil {
		return nil, p, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, p, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, p, err
	}
	return &httpResult{status: resp.StatusCode, body: body, headers: resp.Header, label: p.label}, p, nil
}

func (c *ProxyClient) selectProxyExcluding(exclude *proxyEntry) *proxyEntry {
	n := len(c.pool)
	if n <= 1 || exclude == nil {
		return c.selectProxy()
	}
	start := int(c.counter.Add(1) % uint64(n))
	now := time.Now()
	var fallback *proxyEntry
	for i := 0; i < n; i++ {
		idx := (start + i) % n
		p := c.pool[idx]
		if p == exclude {
			continue
		}
		p.mu.Lock()
		ready := now.After(p.cooldownTill)
		p.mu.Unlock()
		if ready {
			return p
		}
		if fallback == nil {
			fallback = p
		}
	}
	if fallback != nil {
		return fallback
	}
	return c.selectProxy()
}

func (c *ProxyClient) WarmUp(ctx context.Context, pingURL string) {
	start := time.Now()
	var wg sync.WaitGroup
	var okCount, failCount atomic.Int32
	for _, entry := range c.pool {
		wg.Add(1)
		go func(p *proxyEntry) {
			defer wg.Done()
			rctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			res, _, err := c.doGetVia(rctx, p, pingURL)
			if err != nil || res.status != http.StatusOK {
				failCount.Add(1)
				return
			}
			okCount.Add(1)
		}(entry)
	}
	wg.Wait()
	slog.Info("binance proxy pool warm-up", "ok", okCount.Load(), "fail", failCount.Load(), "elapsed_ms", time.Since(start).Milliseconds())
}
