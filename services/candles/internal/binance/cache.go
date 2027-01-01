package binance

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

type CacheConfig struct {
	URL              string
	FreshTTL         time.Duration
	ImmutableTTL     time.Duration
	FreshThresholdMs int64
	PingTimeout      time.Duration
	OpTimeout        time.Duration
}

type Cache struct {
	rdb *redis.Client
	cfg CacheConfig
}

func NewCache(ctx context.Context, cfg CacheConfig) (*Cache, error) {
	if cfg.URL == "" {
		return nil, errors.New("cache: URL required")
	}
	opts, err := redis.ParseURL(cfg.URL)
	if err != nil {
		return nil, err
	}
	rdb := redis.NewClient(opts)
	pingCtx, cancel := context.WithTimeout(ctx, cfg.PingTimeout)
	defer cancel()
	if err := rdb.Ping(pingCtx).Err(); err != nil {
		_ = rdb.Close()
		return nil, err
	}
	return &Cache{rdb: rdb, cfg: cfg}, nil
}

func (c *Cache) Close() error {
	if c == nil || c.rdb == nil {
		return nil
	}
	return c.rdb.Close()
}

func subwindowKey(exchange, market, symbol string, fromMs, toMs int64) string {
	var b strings.Builder
	b.WriteString("aggtrades:")
	b.WriteString(exchange)
	b.WriteByte(':')
	b.WriteString(market)
	b.WriteByte(':')
	b.WriteString(strings.ToUpper(symbol))
	b.WriteByte(':')
	b.WriteString(strconv.FormatInt(fromMs, 10))
	b.WriteByte(':')
	b.WriteString(strconv.FormatInt(toMs, 10))
	return b.String()
}

func (c *Cache) MGet(ctx context.Context, keys []string) map[string][]RestAggTrade {
	out := make(map[string][]RestAggTrade, len(keys))
	if c == nil || c.rdb == nil || len(keys) == 0 {
		return out
	}
	opCtx, cancel := context.WithTimeout(ctx, c.cfg.OpTimeout)
	defer cancel()
	raw, err := c.rdb.MGet(opCtx, keys...).Result()
	if err != nil {
		slog.Warn("cache MGet error", "error", err)
		return out
	}
	for i, v := range raw {
		s, ok := v.(string)
		if !ok || s == "" {
			continue
		}
		var trades []RestAggTrade
		if err := json.Unmarshal([]byte(s), &trades); err != nil {
			continue
		}
		out[keys[i]] = trades
	}
	return out
}

func (c *Cache) Set(ctx context.Context, key string, trades []RestAggTrade, ttl time.Duration) {
	if c == nil || c.rdb == nil || ttl <= 0 {
		return
	}
	data, err := json.Marshal(trades)
	if err != nil {
		return
	}
	opCtx, cancel := context.WithTimeout(ctx, c.cfg.OpTimeout)
	defer cancel()
	if err := c.rdb.Set(opCtx, key, data, ttl).Err(); err != nil {
		slog.Warn("cache Set error", "key", key, "error", err)
	}
}

func (c *Cache) TTLFor(toMs int64) time.Duration {
	if c == nil {
		return 0
	}
	now := time.Now().UnixMilli()
	age := now - toMs
	if age < c.cfg.FreshThresholdMs {
		return 0
	}
	if age < 60_000 {
		return c.cfg.FreshTTL
	}
	return c.cfg.ImmutableTTL
}
