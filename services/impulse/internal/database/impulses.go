package database

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Impulse struct {
	ID              int64
	BaseAsset       string
	Symbol          string
	Exchange        string
	MarketType      string
	Direction       string
	BasePrice       float64
	Price           float64
	Distance        float64
	Timestamp       time.Time
	TotalBuyVolume  float64
	TotalSellVolume float64
	NetVolume       float64
	TradesCount     int
}

type ImpulseFilter struct {
	NetVolume *float64
	Direction *string
	Symbol    *string
	Exchange  *string
	Since     *time.Time
	Limit     *int
}

type ImpulsesRepo struct {
	pool *pgxpool.Pool
}

func NewImpulsesRepo(pool *pgxpool.Pool) *ImpulsesRepo {
	return &ImpulsesRepo{pool: pool}
}

func (r *ImpulsesRepo) Insert(ctx context.Context, imp Impulse) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO impulses (
			base_asset, symbol, exchange, market_type, direction,
			base_price, price, distance, timestamp,
			total_buy_volume, total_sell_volume, net_volume, trades_count
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		imp.BaseAsset, imp.Symbol, imp.Exchange, imp.MarketType, imp.Direction,
		imp.BasePrice, imp.Price, imp.Distance, imp.Timestamp,
		imp.TotalBuyVolume, imp.TotalSellVolume, imp.NetVolume, imp.TradesCount,
	)
	return err
}

func (r *ImpulsesRepo) DeleteOlderThan(ctx context.Context, exchange, marketType string, cutoff time.Time, batch int) (int64, error) {
	var total int64
	for {
		tag, err := r.pool.Exec(ctx, `
			DELETE FROM impulses
			WHERE ctid IN (
				SELECT ctid FROM impulses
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

const impulsesCompactLockID int64 = 8412770145

func (r *ImpulsesRepo) CompactStorage(ctx context.Context) (bool, error) {
	conn, err := r.pool.Acquire(ctx)
	if err != nil {
		return false, err
	}
	defer conn.Release()

	var locked bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, impulsesCompactLockID).Scan(&locked); err != nil {
		return false, err
	}
	if !locked {
		return false, nil
	}
	defer conn.Exec(ctx, `SELECT pg_advisory_unlock($1)`, impulsesCompactLockID)

	if _, err := conn.Exec(ctx, `VACUUM (FULL, ANALYZE) impulses`); err != nil {
		return false, err
	}
	return true, nil
}

func (r *ImpulsesRepo) Query(ctx context.Context, f ImpulseFilter) ([]Impulse, error) {
	var conditions []string
	var args []any
	argIdx := 1

	if f.NetVolume != nil {
		conditions = append(conditions, fmt.Sprintf("net_volume >= $%d", argIdx))
		args = append(args, *f.NetVolume)
		argIdx++
	}
	if f.Direction != nil {
		conditions = append(conditions, fmt.Sprintf("direction = $%d", argIdx))
		args = append(args, *f.Direction)
		argIdx++
	}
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
	if f.Since != nil {
		conditions = append(conditions, fmt.Sprintf("timestamp >= $%d", argIdx))
		args = append(args, *f.Since)
		argIdx++
	}

	query := `SELECT id, base_asset, symbol, exchange, market_type, direction,
		base_price, price, distance, timestamp,
		total_buy_volume, total_sell_volume, net_volume, trades_count
		FROM impulses`

	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	query += " ORDER BY timestamp DESC"

	if f.Limit != nil {
		query += fmt.Sprintf(" LIMIT $%d", argIdx)
		args = append(args, *f.Limit)
		argIdx++
	}

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []Impulse
	for rows.Next() {
		var imp Impulse
		if err := rows.Scan(
			&imp.ID, &imp.BaseAsset, &imp.Symbol, &imp.Exchange, &imp.MarketType, &imp.Direction,
			&imp.BasePrice, &imp.Price, &imp.Distance, &imp.Timestamp,
			&imp.TotalBuyVolume, &imp.TotalSellVolume, &imp.NetVolume, &imp.TradesCount,
		); err != nil {
			return nil, err
		}
		result = append(result, imp)
	}
	return result, rows.Err()
}
