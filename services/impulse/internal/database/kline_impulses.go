package database

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type KlineImpulse struct {
	ID         int64
	BaseAsset  string
	Symbol     string
	Exchange   string
	MarketType string
	Interval   string
	Direction  string
	Percent    float64
	Timestamp  time.Time
}

type KlineImpulseFilter struct {
	Interval *string
	Exchange *string
	Since    *time.Time
}

type KlineImpulsesRepo struct {
	pool *pgxpool.Pool
}

func NewKlineImpulsesRepo(pool *pgxpool.Pool) *KlineImpulsesRepo {
	return &KlineImpulsesRepo{pool: pool}
}

func (r *KlineImpulsesRepo) Insert(ctx context.Context, imp KlineImpulse) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO kline_impulses (
			base_asset, symbol, exchange, market_type, interval, direction, percent, timestamp
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		imp.BaseAsset, imp.Symbol, imp.Exchange, imp.MarketType, imp.Interval,
		imp.Direction, imp.Percent, imp.Timestamp,
	)
	return err
}

func (r *KlineImpulsesRepo) Query(ctx context.Context, f KlineImpulseFilter) ([]KlineImpulse, error) {
	query := `
		SELECT id, base_asset, symbol, exchange, market_type, interval, direction, percent, timestamp
		FROM kline_impulses WHERE 1=1`
	args := []any{}

	if f.Interval != nil {
		args = append(args, *f.Interval)
		query += fmt.Sprintf(" AND interval = $%d", len(args))
	}
	if f.Exchange != nil {
		args = append(args, *f.Exchange)
		query += fmt.Sprintf(" AND exchange = $%d", len(args))
	}
	if f.Since != nil {
		args = append(args, *f.Since)
		query += fmt.Sprintf(" AND timestamp >= $%d", len(args))
	}
	query += " ORDER BY timestamp DESC LIMIT 500"

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []KlineImpulse
	for rows.Next() {
		var item KlineImpulse
		if err := rows.Scan(
			&item.ID, &item.BaseAsset, &item.Symbol, &item.Exchange, &item.MarketType,
			&item.Interval, &item.Direction, &item.Percent, &item.Timestamp,
		); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (r *KlineImpulsesRepo) DeleteOlderThan(ctx context.Context, exchange, marketType string, cutoff time.Time, batch int) (int64, error) {
	var total int64
	for {
		tag, err := r.pool.Exec(ctx, `
			DELETE FROM kline_impulses
			WHERE ctid IN (
				SELECT ctid FROM kline_impulses
				WHERE exchange = $1 AND market_type = $2 AND timestamp < $3
				LIMIT $4
			)
		`, exchange, marketType, cutoff, batch)
		if err != nil {
			return total, err
		}
		affected := tag.RowsAffected()
		total += affected
		if affected == 0 {
			return total, nil
		}
		select {
		case <-ctx.Done():
			return total, ctx.Err()
		default:
		}
	}
}
