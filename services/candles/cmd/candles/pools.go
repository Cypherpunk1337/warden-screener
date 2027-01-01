package main

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

func connectCandlePools(ctx context.Context, url string, writers int) (*pgxpool.Pool, *pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, nil, err
	}
	if writers < 1 || writers >= int(cfg.MaxConns) {
		return nil, nil, fmt.Errorf("CANDLE_WRITE_WORKERS must be positive and smaller than database pool_max_conns (%d)", cfg.MaxConns)
	}
	writeCfg := cfg.Copy()
	writeCfg.MaxConns = int32(writers)
	writeCfg.MinConns = min(writeCfg.MinConns, writeCfg.MaxConns)
	writeCfg.MinIdleConns = min(writeCfg.MinIdleConns, writeCfg.MaxConns)
	cfg.MaxConns -= int32(writers)
	cfg.MinConns = min(cfg.MinConns, cfg.MaxConns)
	cfg.MinIdleConns = min(cfg.MinIdleConns, cfg.MaxConns)
	writes, err := pgxpool.NewWithConfig(ctx, writeCfg)
	if err != nil {
		return nil, nil, err
	}
	backfills, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		writes.Close()
		return nil, nil, err
	}
	for _, pool := range []*pgxpool.Pool{writes, backfills} {
		if err := pool.Ping(ctx); err != nil {
			writes.Close()
			backfills.Close()
			return nil, nil, err
		}
	}
	return writes, backfills, nil
}
