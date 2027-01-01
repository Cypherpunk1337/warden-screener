package liveproxy

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestFilterKeepsOnlyWorkingProxies(t *testing.T) {
	target := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer target.Close()
	unpaid := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusPaymentRequired) }))
	defer unpaid.Close()
	working := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer working.Close()
	silent, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	go func() {
		for {
			c, err := silent.Accept()
			if err != nil {
				return
			}
			go io.Copy(io.Discard, c)
		}
	}()

	dead := unpaid.URL + ",http://" + silent.Addr().String() + ",http://127.0.0.1:1,garbage"
	plain := "http://exchange.test/"
	ctx, timeout := context.Background(), 500*time.Millisecond

	if got := Filter(ctx, dead+", "+working.URL, plain, timeout); got != working.URL {
		t.Fatalf("got %q, want only the working proxy", got)
	}
	if got := Filter(ctx, dead, plain, timeout); got != "" {
		t.Fatalf("got %q, want direct connection", got)
	}
	if got := Filter(ctx, unpaid.URL, target.URL, timeout); got != "" {
		t.Fatalf("unpaid CONNECT proxy kept: %q", got)
	}
	if got := Filter(ctx, "", plain, timeout); got != "" {
		t.Fatalf("got %q for an empty list", got)
	}
}
