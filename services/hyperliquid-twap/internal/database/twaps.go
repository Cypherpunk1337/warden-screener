package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type TwapRow struct {
	TwapID              int64
	Hash                string
	UserAddress         string
	Coin                string
	MarketType          string
	Side                string
	Sz                  float64
	Minutes             int
	Randomize           bool
	ReduceOnly          bool
	StartedAt           time.Time
	ExecutedSz          float64
	ExecutedNtl         float64
	TotalNtlAtDetect    float64
	Status              string
	Description         string
	PublishedMilestones []int
	DetectedAt          time.Time
	LastSeenAt          time.Time
	FinalizedAt         *time.Time
}

type Repo struct {
	pool *pgxpool.Pool
}

func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool}
}

func (r *Repo) Upsert(ctx context.Context, t TwapRow) error {
	if t.PublishedMilestones == nil {
		t.PublishedMilestones = []int{}
	}
	msJSON, err := json.Marshal(t.PublishedMilestones)
	if err != nil {
		return err
	}
	var description any
	if t.Description != "" {
		description = t.Description
	}
	var finalizedAt any
	if t.FinalizedAt != nil {
		finalizedAt = *t.FinalizedAt
	}
	_, err = r.pool.Exec(ctx, `
		INSERT INTO twap_orders (
			twap_id, hash, user_address, coin, market_type, side,
			sz, minutes, randomize, reduce_only,
			started_at, executed_sz, executed_ntl, total_ntl_at_detect,
			status, description, published_milestones,
			detected_at, last_seen_at, finalized_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)
		ON CONFLICT (twap_id) DO UPDATE SET
			executed_sz = EXCLUDED.executed_sz,
			executed_ntl = EXCLUDED.executed_ntl,
			status = EXCLUDED.status,
			description = COALESCE(EXCLUDED.description, twap_orders.description),
			published_milestones = EXCLUDED.published_milestones,
			last_seen_at = EXCLUDED.last_seen_at,
			finalized_at = COALESCE(EXCLUDED.finalized_at, twap_orders.finalized_at)
	`,
		t.TwapID, t.Hash, t.UserAddress, t.Coin, t.MarketType, t.Side,
		t.Sz, t.Minutes, t.Randomize, t.ReduceOnly,
		t.StartedAt, t.ExecutedSz, t.ExecutedNtl, t.TotalNtlAtDetect,
		t.Status, description, msJSON,
		t.DetectedAt, t.LastSeenAt, finalizedAt,
	)
	return err
}

type TwapFilter struct {
	Coin     *string
	User     *string
	Statuses []string
	Since    *time.Time
	Limit    *int
}

const twapSelectColumns = `twap_id, hash, user_address, coin, market_type, side,
		sz, minutes, randomize, reduce_only,
		started_at, executed_sz, executed_ntl, total_ntl_at_detect,
		status, COALESCE(description, ''), published_milestones,
		detected_at, last_seen_at, finalized_at`

func scanTwapRow(row pgx.Row) (TwapRow, error) {
	var t TwapRow
	var msJSON []byte
	if err := row.Scan(
		&t.TwapID, &t.Hash, &t.UserAddress, &t.Coin, &t.MarketType, &t.Side,
		&t.Sz, &t.Minutes, &t.Randomize, &t.ReduceOnly,
		&t.StartedAt, &t.ExecutedSz, &t.ExecutedNtl, &t.TotalNtlAtDetect,
		&t.Status, &t.Description, &msJSON,
		&t.DetectedAt, &t.LastSeenAt, &t.FinalizedAt,
	); err != nil {
		return TwapRow{}, err
	}
	if err := json.Unmarshal(msJSON, &t.PublishedMilestones); err != nil {
		t.PublishedMilestones = nil
	}
	return t, nil
}

func (r *Repo) QueryTwaps(ctx context.Context, f TwapFilter) ([]TwapRow, error) {
	var conditions []string
	var args []any
	argIdx := 1

	if f.Coin != nil {
		conditions = append(conditions, fmt.Sprintf("coin = $%d", argIdx))
		args = append(args, *f.Coin)
		argIdx++
	}
	if f.User != nil {
		conditions = append(conditions, fmt.Sprintf("user_address = $%d", argIdx))
		args = append(args, *f.User)
		argIdx++
	}
	if len(f.Statuses) > 0 {
		placeholders := make([]string, 0, len(f.Statuses))
		for _, s := range f.Statuses {
			placeholders = append(placeholders, fmt.Sprintf("$%d", argIdx))
			args = append(args, s)
			argIdx++
		}
		conditions = append(conditions, "status IN ("+strings.Join(placeholders, ",")+")")
	}
	if f.Since != nil {
		conditions = append(conditions, fmt.Sprintf("detected_at >= $%d", argIdx))
		args = append(args, *f.Since)
		argIdx++
	}

	query := "SELECT " + twapSelectColumns + " FROM twap_orders"
	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	query += " ORDER BY detected_at DESC"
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
	var result []TwapRow
	for rows.Next() {
		t, err := scanTwapRow(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, t)
	}
	return result, rows.Err()
}

func (r *Repo) FindTwap(ctx context.Context, twapID int64) (TwapRow, bool, error) {
	row := r.pool.QueryRow(ctx, "SELECT "+twapSelectColumns+" FROM twap_orders WHERE twap_id = $1", twapID)
	t, err := scanTwapRow(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return TwapRow{}, false, nil
		}
		return TwapRow{}, false, err
	}
	return t, true, nil
}

type SliceFillRow struct {
	TwapID int64
	Time   time.Time
	Px     float64
	Sz     float64
	Side   string
	Dir    string
	Oid    int64
	Tid    int64
	Hash   string
}

func (r *Repo) InsertSliceFill(ctx context.Context, f SliceFillRow) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
		INSERT INTO twap_slice_fills (twap_id, time, px, sz, side, dir, oid, tid, hash)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (oid, tid) DO NOTHING
	`,
		f.TwapID, f.Time, f.Px, f.Sz, f.Side, f.Dir, f.Oid, f.Tid, f.Hash,
	)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (r *Repo) LoadSliceFills(ctx context.Context, twapID int64) ([]SliceFillRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT twap_id, time, px, sz, side, COALESCE(dir, ''), COALESCE(oid, 0), COALESCE(tid, 0), COALESCE(hash, '')
		FROM twap_slice_fills
		WHERE twap_id = $1
		ORDER BY time ASC
	`, twapID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SliceFillRow
	for rows.Next() {
		var f SliceFillRow
		if err := rows.Scan(&f.TwapID, &f.Time, &f.Px, &f.Sz, &f.Side, &f.Dir, &f.Oid, &f.Tid, &f.Hash); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

type FinalizedRow struct {
	Hash        string
	TwapID      int64
	FinalizedAt time.Time
}

func (r *Repo) LoadFinalized(ctx context.Context, since time.Time) ([]FinalizedRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT COALESCE(hash, ''), twap_id, finalized_at
		FROM twap_orders
		WHERE status IN ('finished','terminated','error')
		  AND finalized_at IS NOT NULL
		  AND finalized_at >= $1
	`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]FinalizedRow, 0)
	for rows.Next() {
		var f FinalizedRow
		if err := rows.Scan(&f.Hash, &f.TwapID, &f.FinalizedAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (r *Repo) LoadActive(ctx context.Context) ([]TwapRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT twap_id, hash, user_address, coin, market_type, side,
		       sz, minutes, randomize, reduce_only,
		       started_at, executed_sz, executed_ntl, total_ntl_at_detect,
		       status, COALESCE(description, ''), published_milestones,
		       detected_at, last_seen_at, finalized_at
		FROM twap_orders
		WHERE status = 'activated'
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []TwapRow
	for rows.Next() {
		var t TwapRow
		var msJSON []byte
		if err := rows.Scan(
			&t.TwapID, &t.Hash, &t.UserAddress, &t.Coin, &t.MarketType, &t.Side,
			&t.Sz, &t.Minutes, &t.Randomize, &t.ReduceOnly,
			&t.StartedAt, &t.ExecutedSz, &t.ExecutedNtl, &t.TotalNtlAtDetect,
			&t.Status, &t.Description, &msJSON,
			&t.DetectedAt, &t.LastSeenAt, &t.FinalizedAt,
		); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(msJSON, &t.PublishedMilestones); err != nil {
			t.PublishedMilestones = nil
		}
		result = append(result, t)
	}
	return result, rows.Err()
}

func (r *Repo) DeleteFinalizedBefore(ctx context.Context, before time.Time, batchSize int) (int64, error) {
	tag, err := r.pool.Exec(ctx, `
		DELETE FROM twap_orders WHERE twap_id IN (
			SELECT twap_id FROM twap_orders
			WHERE status IN ('finished','terminated','error')
			  AND finalized_at IS NOT NULL
			  AND finalized_at < $1
			LIMIT $2
		)
	`, before, batchSize)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (r *Repo) DeleteSliceFillsBefore(ctx context.Context, before time.Time, batchSize int) (int64, error) {
	tag, err := r.pool.Exec(ctx, `
		DELETE FROM twap_slice_fills WHERE id IN (
			SELECT id FROM twap_slice_fills WHERE time < $1 LIMIT $2
		)
	`, before, batchSize)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
