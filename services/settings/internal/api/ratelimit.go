package api

import (
	"context"
	"net/http"
	"sync"
	"time"
	"warden/internal/localuser"

	"golang.org/x/time/rate"
)

type rateLimiter struct {
	perMinute int
	burst     int
	ttl       time.Duration
	mu        sync.Mutex
	limiters  map[string]*limiterEntry
}

type limiterEntry struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

func newRateLimiter(perMinute, burst int, ttl time.Duration) *rateLimiter {
	return &rateLimiter{
		perMinute: perMinute,
		burst:     burst,
		ttl:       ttl,
		limiters:  make(map[string]*limiterEntry),
	}
}

func (rl *rateLimiter) disabled() bool {
	return rl.perMinute <= 0
}

func (rl *rateLimiter) allow(key string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	entry, ok := rl.limiters[key]
	if !ok {
		entry = &limiterEntry{limiter: rate.NewLimiter(rate.Limit(float64(rl.perMinute)/60.0), rl.burst)}
		rl.limiters[key] = entry
	}
	entry.lastSeen = time.Now()
	return entry.limiter.Allow()
}

func (rl *rateLimiter) Run(ctx context.Context) {
	if rl.disabled() || rl.ttl <= 0 {
		return
	}
	ticker := time.NewTicker(rl.ttl)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			rl.mu.Lock()
			cutoff := time.Now().Add(-rl.ttl)
			for k, e := range rl.limiters {
				if e.lastSeen.Before(cutoff) {
					delete(rl.limiters, k)
				}
			}
			rl.mu.Unlock()
		}
	}
}

func (h *Handler) rateLimitByUser(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h.writeLimiter.disabled() {
			next(w, r)
			return
		}
		if !h.writeLimiter.allow(localuser.ID.String()) {
			writeError(w, http.StatusTooManyRequests, "rate limit exceeded")
			return
		}
		next(w, r)
	}
}
