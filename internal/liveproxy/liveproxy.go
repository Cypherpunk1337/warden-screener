package liveproxy

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

func Filter(ctx context.Context, raw, probeURL string, timeout time.Duration) string {
	var proxies []string
	for _, p := range strings.Split(raw, ",") {
		if p = strings.TrimSpace(p); p != "" {
			proxies = append(proxies, p)
		}
	}
	if len(proxies) == 0 {
		return ""
	}

	alive := make([]bool, len(proxies))
	var wg sync.WaitGroup
	for i, p := range proxies {
		wg.Go(func() { alive[i] = check(ctx, p, probeURL, timeout) })
	}
	wg.Wait()

	kept := make([]string, 0, len(proxies))
	for i, p := range proxies {
		if alive[i] {
			kept = append(kept, p)
		}
	}
	switch dead := len(proxies) - len(kept); {
	case len(kept) == 0:
		slog.Warn("no working proxies, connecting directly", "dead", dead)
	case dead > 0:
		slog.Warn("dead proxies skipped", "dead", dead, "working", len(kept))
	default:
		slog.Info("proxies checked", "working", len(kept))
	}
	return strings.Join(kept, ",")
}

func check(ctx context.Context, proxy, probeURL string, timeout time.Duration) bool {
	u, err := url.Parse(proxy)
	if err != nil || u.Host == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, probeURL, nil)
	if err != nil {
		return false
	}
	transport := &http.Transport{Proxy: http.ProxyURL(u), DisableKeepAlives: true}
	resp, err := transport.RoundTrip(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode != http.StatusPaymentRequired && resp.StatusCode != http.StatusProxyAuthRequired
}
