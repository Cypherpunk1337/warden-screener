package database

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type BigTrade struct {
	ID         int64
	BaseAsset  string
	Symbol     string
	Exchange   string
	MarketType string
	Side       string
	Notional   float64
	Qty        float64
	FirstPrice float64
	LastPrice  float64
	MovePct    float64
	Levels     int
	Trades     int
	Timestamp  time.Time
}

type BigTradeFilter struct {
	Symbol     *string
	Exchange   *string
	MarketType *string
	MinNotiona *float64
	MinMovePct *float64
	Since      *time.Time
	Limit      *int
}

type BigTradesRepo struct {
	pool *pgxpool.Pool
}

func NewBigTradesRepo(pool *pgxpool.Pool) *BigTradesRepo {
	return &BigTradesRepo{pool: pool}
}

func (r *BigTradesRepo) Insert(ctx context.Context, bt BigTrade) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO big_trades (
			base_asset, symbol, exchange, market_type, side,
			notional, qty, first_price, last_price, move_pct, levels, trades, timestamp
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
	`, bt.BaseAsset, bt.Symbol, bt.Exchange, bt.MarketType, bt.Side,
		bt.Notional, bt.Qty, bt.FirstPrice, bt.LastPrice, bt.MovePct, bt.Levels, bt.Trades, bt.Timestamp)
	return err
}

func (r *BigTradesRepo) DeleteOlderThan(ctx context.Context, exchange, marketType string, cutoff time.Time) (int64, error) {
	tag, err := r.pool.Exec(ctx, `
		DELETE FROM big_trades
		WHERE exchange = $1 AND market_type = $2 AND timestamp < $3
	`, exchange, marketType, cutoff)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (r *BigTradesRepo) Query(ctx context.Context, f BigTradeFilter) ([]BigTrade, error) {
	var conditions []string
	var args []any
	argIdx := 1

	if f.Symbol != nil {
		conditions = append(conditions, fmt.Sprintf("symbol = $%d", argIdx))
		args = append(args, *f.Symbol)
		argIdx++
	}
	if f.Exchange != nil {
		conditions = append(conditions, fmt.Sprintf("exchange = $%d", argIdx))
		args = append(args, *f.Exchange)
		argIdx++
	}
	if f.MarketType != nil {
		conditions = append(conditions, fmt.Sprintf("market_type = $%d", argIdx))
		args = append(args, *f.MarketType)
		argIdx++
	}
	if f.MinNotiona != nil {
		conditions = append(conditions, fmt.Sprintf("notional >= $%d", argIdx))
		args = append(args, *f.MinNotiona)
		argIdx++
	}
	if f.MinMovePct != nil {
		conditions = append(conditions, fmt.Sprintf("abs(move_pct) >= $%d", argIdx))
		args = append(args, *f.MinMovePct)
		argIdx++
	}
	if f.Since != nil {
		conditions = append(conditions, fmt.Sprintf("timestamp >= $%d", argIdx))
		args = append(args, *f.Since)
		argIdx++
	}

	query := `SELECT id, base_asset, symbol, exchange, market_type, side,
		notional, qty, first_price, last_price, move_pct, levels, trades, timestamp
		FROM big_trades`
	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	if f.MinMovePct != nil {
		query = "WITH matched AS MATERIALIZED (" + query + ") SELECT * FROM matched"
	}
	query += " ORDER BY timestamp DESC"
	if f.Limit != nil {
		query += fmt.Sprintf(" LIMIT $%d", argIdx)
		args = append(args, *f.Limit)
	}

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []BigTrade
	for rows.Next() {
		var bt BigTrade
		if err := rows.Scan(
			&bt.ID, &bt.BaseAsset, &bt.Symbol, &bt.Exchange, &bt.MarketType, &bt.Side,
			&bt.Notional, &bt.Qty, &bt.FirstPrice, &bt.LastPrice, &bt.MovePct,
			&bt.Levels, &bt.Trades, &bt.Timestamp,
		); err != nil {
			return nil, err
		}
		result = append(result, bt)
	}
	return result, rows.Err()
}
