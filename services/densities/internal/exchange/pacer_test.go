package exchange

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestPacerSpacesCallsAcrossGoroutines(t *testing.T) {
	p := NewPacer(20 * time.Millisecond)
	ctx := context.Background()
	var mu sync.Mutex
	var stamps []time.Time
	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 4 {
				if !p.Wait(ctx) {
					t.Error("unexpected cancel")
					return
				}
				mu.Lock()
				stamps = append(stamps, time.Now())
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if len(stamps) != 20 {
		t.Fatalf("expected 20 calls, got %d", len(stamps))
	}
	first, last := stamps[0], stamps[0]
	for _, s := range stamps {
		if s.Before(first) {
			first = s
		}
		if s.After(last) {
			last = s
		}
	}
	if span := last.Sub(first); span < 19*18*time.Millisecond {
		t.Fatalf("calls not paced: 20 calls within %v", span)
	}
}

func TestPacerStopsOnCancel(t *testing.T) {
	p := NewPacer(time.Hour)
	ctx, cancel := context.WithCancel(context.Background())
	if !p.Wait(ctx) {
		t.Fatal("first slot must be immediate")
	}
	cancel()
	if p.Wait(ctx) {
		t.Fatal("wait must fail after cancel")
	}
}
