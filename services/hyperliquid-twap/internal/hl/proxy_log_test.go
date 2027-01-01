package hl

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestProxyPasswordNeverReachesLogs(t *testing.T) {
	unpaid := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusPaymentRequired) }))
	defer unpaid.Close()
	host := strings.TrimPrefix(unpaid.URL, "http://")

	var out bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&out, nil)))
	defer slog.SetDefault(previous)

	for _, proxy := range []string{"http://user:topsecret@" + host, "http://user:topsecret@host:bad port"} {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		c := &wsConn{pool: &WSPool{url: "wss://exchange.test/ws", initialBackoff: time.Second}, proxyURL: proxy, ctx: ctx, cancel: cancel}
		c.run()
		cancel()
	}
	if _, err := NewClient("https://exchange.test", time.Second, []string{"http://user:topsecret@host:bad port"}, time.Second); err == nil || strings.Contains(err.Error(), "topsecret") {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out.String(), host) {
		t.Fatalf("proxy host missing from logs: %s", out.String())
	}
	if strings.Contains(out.String(), "topsecret") {
		t.Fatalf("password leaked: %s", out.String())
	}
}
