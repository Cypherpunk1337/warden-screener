package database

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrDrawingsQuota = errors.New("drawings quota exceeded")

type Drawing struct {
	ID        string
	Market    string
	Data      []byte
	UpdatedAt time.Time
}

type DrawingsRepo struct {
	pool *pgxpool.Pool
}

func NewDrawingsRepo(pool *pgxpool.Pool) *DrawingsRepo {
	return &DrawingsRepo{pool: pool}
}

func (r *DrawingsRepo) List(ctx context.Context, userID uuid.UUID, markets []string) ([]Drawing, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, market, data, updated_at
		FROM user_drawings
		WHERE user_id = $1 AND (cardinality($2::text[]) = 0 OR market = ANY($2::text[]))
		ORDER BY market, updated_at, id
	`, userID, markets)
	if err != nil {
		return nil, fmt.Errorf("select drawings: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Drawing, error) {
		var d Drawing
		err := row.Scan(&d.ID, &d.Market, &d.Data, &d.UpdatedAt)
		return d, err
	})
}

func (r *DrawingsRepo) Apply(ctx context.Context, userID uuid.UUID, upserts []Drawing, deletes []string, maxPerUser int) ([]string, error) {
	affected := map[string]struct{}{}
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "drawings:"+userID.String()); err != nil {
			return fmt.Errorf("lock: %w", err)
		}

		if len(deletes) > 0 {
			rows, err := tx.Query(ctx, `
				DELETE FROM user_drawings
				WHERE user_id = $1 AND id = ANY($2::text[])
				RETURNING market
			`, userID, deletes)
			if err != nil {
				return fmt.Errorf("delete drawings: %w", err)
			}
			markets, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil {
				return fmt.Errorf("scan deleted drawings: %w", err)
			}
			for _, m := range markets {
				affected[m] = struct{}{}
			}
		}

		if len(upserts) > 0 {
			ids := make([]string, len(upserts))
			markets := make([]string, len(upserts))
			data := make([]string, len(upserts))
			for i, d := range upserts {
				ids[i], markets[i], data[i] = d.ID, d.Market, string(d.Data)
			}
			rows, err := tx.Query(ctx, `
				WITH incoming AS (
					SELECT * FROM unnest($2::text[], $3::text[], $4::text[]) AS t(id, market, data)
				), previous AS (
					SELECT d.id, d.market FROM user_drawings d
					JOIN incoming i ON i.id = d.id
					WHERE d.user_id = $1
				), upserted AS (
					INSERT INTO user_drawings (user_id, id, market, data, updated_at)
					SELECT $1, id, market, data::jsonb, clock_timestamp() FROM incoming
					ON CONFLICT (user_id, id) DO UPDATE
					SET market = EXCLUDED.market, data = EXCLUDED.data, updated_at = EXCLUDED.updated_at
					RETURNING market
				)
				SELECT market FROM upserted
				UNION
				SELECT market FROM previous
			`, userID, ids, markets, data)
			if err != nil {
				return fmt.Errorf("upsert drawings: %w", err)
			}
			list, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil {
				return fmt.Errorf("scan upserted drawings: %w", err)
			}
			for _, m := range list {
				affected[m] = struct{}{}
			}
		}

		if maxPerUser > 0 {
			var count int
			if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM user_drawings WHERE user_id = $1`, userID).Scan(&count); err != nil {
				return fmt.Errorf("count drawings: %w", err)
			}
			if count > maxPerUser {
				return ErrDrawingsQuota
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(affected))
	for m := range affected {
		out = append(out, m)
	}
	sort.Strings(out)
	return out, nil
}
