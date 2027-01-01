package binance

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestGetWaitsForCooldown(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits.Add(1) }))
	defer srv.Close()
	c, err := NewProxyClient(time.Second, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	c.pool[0].markCooldown(time.Now().Add(150 * time.Millisecond))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, _, err := c.Get(ctx, srv.URL); !errors.Is(err, context.DeadlineExceeded) || hits.Load() != 0 {
		t.Fatalf("err = %v, hits = %d, want no request during cooldown", err, hits.Load())
	}
	start := time.Now()
	if _, _, err := c.Get(context.Background(), srv.URL); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed < 90*time.Millisecond {
		t.Fatalf("request sent after %s, before cooldown ended", elapsed)
	}
}

func TestGetPacesConcurrentRequests(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	c, err := NewProxyClient(time.Second, 20*time.Millisecond, nil)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			if _, _, err := c.Get(context.Background(), srv.URL); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if elapsed := time.Since(start); elapsed < 180*time.Millisecond {
		t.Fatalf("10 requests took %s, want at least 180ms", elapsed)
	}
}

func TestAcquireFailsFastOnLongBan(t *testing.T) {
	c, err := NewProxyClient(time.Second, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	c.pool[0].markCooldown(time.Now().Add(time.Hour))
	if _, err := c.acquire(context.Background(), 50*time.Millisecond); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("err = %v, want ErrRateLimited", err)
	}
}
