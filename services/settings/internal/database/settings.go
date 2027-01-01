package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"warden/services/settings/internal/mergepatch"
)

const (
	ReasonWrite   = "write"
	ReasonRestore = "restore"
)

var ErrDocTooLarge = errors.New("settings document too large")

type Doc struct {
	UserID    uuid.UUID
	Schema    int
	Rev       int64
	Data      map[string]any
	UpdatedAt time.Time
}

type HistoryEntry struct {
	ID               int64
	Schema           int
	Rev              int64
	Data             map[string]any
	VersionUpdatedAt time.Time
	Reason           string
	CreatedAt        time.Time
}

type SectionsRow struct {
	UserID    uuid.UUID
	Rev       int64
	UpdatedAt time.Time
	Data      map[string]any
}

type MutateFunc func(cur Doc, exists, otherSchemas bool) (map[string]any, error)

type SettingsRepo struct {
	pool            *pgxpool.Pool
	historyInterval time.Duration
	historyLimit    int
	docMaxBytes     int
}

func NewSettingsRepo(pool *pgxpool.Pool, historyInterval time.Duration, historyLimit, docMaxBytes int) *SettingsRepo {
	return &SettingsRepo{pool: pool, historyInterval: historyInterval, historyLimit: historyLimit, docMaxBytes: docMaxBytes}
}

func decodeData(raw []byte) (map[string]any, error) {
	return mergepatch.DecodeObject(raw)
}

func (r *SettingsRepo) Latest(ctx context.Context, userID uuid.UUID, maxSchema int) (Doc, bool, error) {
	var d Doc
	var raw []byte
	err := r.pool.QueryRow(ctx, `
		SELECT user_id, schema, rev, data, updated_at
		FROM user_settings
		WHERE user_id = $1 AND schema <= $2
		ORDER BY updated_at DESC, schema DESC
		LIMIT 1
	`, userID, maxSchema).Scan(&d.UserID, &d.Schema, &d.Rev, &raw, &d.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Doc{}, false, nil
	}
	if err != nil {
		return Doc{}, false, fmt.Errorf("select latest settings: %w", err)
	}
	if d.Data, err = decodeData(raw); err != nil {
		return Doc{}, false, fmt.Errorf("decode settings: %w", err)
	}
	return d, true, nil
}

func (r *SettingsRepo) Mutate(ctx context.Context, userID uuid.UUID, schema int, reason string, fn MutateFunc) (Doc, []string, error) {
	var result Doc
	var changed []string
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var err error
		result, changed, err = r.mutateTx(ctx, tx, userID, schema, reason, fn)
		return err
	})
	if err != nil {
		return Doc{}, nil, err
	}
	return result, changed, nil
}

func (r *SettingsRepo) mutateTx(ctx context.Context, tx pgx.Tx, userID uuid.UUID, schema int, reason string, fn MutateFunc) (Doc, []string, error) {
	var result Doc
	var changed []string
	err := func() error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "settings:"+userID.String()); err != nil {
			return fmt.Errorf("lock: %w", err)
		}

		var cur Doc
		var raw []byte
		exists := true
		err := tx.QueryRow(ctx, `
			SELECT user_id, schema, rev, data, updated_at
			FROM user_settings
			WHERE user_id = $1 AND schema = $2
		`, userID, schema).Scan(&cur.UserID, &cur.Schema, &cur.Rev, &raw, &cur.UpdatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			exists = false
			cur = Doc{UserID: userID, Schema: schema, Data: map[string]any{}}
		} else if err != nil {
			return fmt.Errorf("select settings: %w", err)
		} else if cur.Data, err = decodeData(raw); err != nil {
			return fmt.Errorf("decode settings: %w", err)
		}

		otherSchemas := false
		if !exists {
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM user_settings WHERE user_id = $1)`, userID).Scan(&otherSchemas); err != nil {
				return fmt.Errorf("select other schemas: %w", err)
			}
		}

		input := cur
		input.Data = mergepatch.Clone(cur.Data).(map[string]any)
		next, err := fn(input, exists, otherSchemas)
		if err != nil {
			return err
		}

		changed = changedKeys(cur.Data, next)
		if len(changed) == 0 {
			result = cur
			return nil
		}

		encoded, err := json.Marshal(next)
		if err != nil {
			return fmt.Errorf("encode settings: %w", err)
		}
		if r.docMaxBytes > 0 && len(encoded) > r.docMaxBytes {
			return ErrDocTooLarge
		}

		if exists {
			if err := r.snapshot(ctx, tx, cur, reason); err != nil {
				return err
			}
		}

		result = Doc{UserID: userID, Schema: schema, Rev: cur.Rev + 1, Data: next}
		if err := tx.QueryRow(ctx, `
			INSERT INTO user_settings (user_id, schema, rev, data, updated_at)
			VALUES ($1, $2, $3, $4, clock_timestamp())
			ON CONFLICT (user_id, schema) DO UPDATE
			SET rev = EXCLUDED.rev, data = EXCLUDED.data,
			    updated_at = EXCLUDED.updated_at
			RETURNING updated_at
		`, userID, schema, result.Rev, encoded).Scan(&result.UpdatedAt); err != nil {
			return fmt.Errorf("upsert settings: %w", err)
		}
		return nil
	}()
	if err != nil {
		return Doc{}, nil, err
	}
	return result, changed, nil
}

func (r *SettingsRepo) snapshot(ctx context.Context, tx pgx.Tx, cur Doc, reason string) error {
	if reason == ReasonWrite && r.historyInterval > 0 {
		var recent bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM user_settings_history
				WHERE user_id = $1 AND schema = $2 AND created_at > clock_timestamp() - make_interval(secs => $3)
			)
		`, cur.UserID, cur.Schema, r.historyInterval.Seconds()).Scan(&recent); err != nil {
			return fmt.Errorf("select recent history: %w", err)
		}
		if recent {
			return nil
		}
	}
	encoded, err := json.Marshal(cur.Data)
	if err != nil {
		return fmt.Errorf("encode history: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO user_settings_history (user_id, schema, rev, data, version_updated_at, reason, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, clock_timestamp())
	`, cur.UserID, cur.Schema, cur.Rev, encoded, cur.UpdatedAt, reason); err != nil {
		return fmt.Errorf("insert history: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM user_settings_history
		WHERE user_id = $1 AND schema = $2 AND id NOT IN (
			SELECT id FROM user_settings_history
			WHERE user_id = $1 AND schema = $2
			ORDER BY id DESC
			LIMIT $3
		)
	`, cur.UserID, cur.Schema, r.historyLimit); err != nil {
		return fmt.Errorf("prune history: %w", err)
	}
	return nil
}

func changedKeys(prev, next map[string]any) []string {
	var out []string
	for k, v := range next {
		if pv, ok := prev[k]; !ok || !reflect.DeepEqual(pv, v) {
			out = append(out, k)
		}
	}
	for k := range prev {
		if _, ok := next[k]; !ok {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func (r *SettingsRepo) History(ctx context.Context, userID uuid.UUID) ([]HistoryEntry, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, schema, rev, version_updated_at, reason, created_at
		FROM user_settings_history
		WHERE user_id = $1
		ORDER BY id DESC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("select history: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (HistoryEntry, error) {
		var e HistoryEntry
		err := row.Scan(&e.ID, &e.Schema, &e.Rev, &e.VersionUpdatedAt, &e.Reason, &e.CreatedAt)
		return e, err
	})
}

func (r *SettingsRepo) historyEntry(ctx context.Context, userID uuid.UUID, id int64) (HistoryEntry, bool, error) {
	var e HistoryEntry
	var raw []byte
	err := r.pool.QueryRow(ctx, `
		SELECT id, schema, rev, data, version_updated_at, reason, created_at
		FROM user_settings_history
		WHERE user_id = $1 AND id = $2
	`, userID, id).Scan(&e.ID, &e.Schema, &e.Rev, &raw, &e.VersionUpdatedAt, &e.Reason, &e.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return HistoryEntry{}, false, nil
	}
	if err != nil {
		return HistoryEntry{}, false, fmt.Errorf("select history entry: %w", err)
	}
	if e.Data, err = decodeData(raw); err != nil {
		return HistoryEntry{}, false, fmt.Errorf("decode history entry: %w", err)
	}
	return e, true, nil
}

func (r *SettingsRepo) RestoreUser(ctx context.Context, userID uuid.UUID, historyID int64) (Doc, []string, bool, error) {
	entry, ok, err := r.historyEntry(ctx, userID, historyID)
	if err != nil || !ok {
		return Doc{}, nil, ok, err
	}
	doc, changed, err := r.Mutate(ctx, userID, entry.Schema, ReasonRestore, func(Doc, bool, bool) (map[string]any, error) {
		return entry.Data, nil
	})
	return doc, changed, true, err
}

type RestoreResult struct {
	Doc     Doc
	Changed []string
}

func (r *SettingsRepo) RestoreAt(ctx context.Context, at time.Time, schema int) ([]RestoreResult, int, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT s.user_id, h.data
		FROM user_settings s
		LEFT JOIN LATERAL (
			SELECT data FROM user_settings_history
			WHERE user_id = s.user_id AND schema = s.schema AND version_updated_at <= $1
			ORDER BY version_updated_at DESC, id DESC
			LIMIT 1
		) h ON TRUE
		WHERE s.schema = $2 AND s.updated_at > $1
	`, at, schema)
	if err != nil {
		return nil, 0, fmt.Errorf("select restore candidates: %w", err)
	}
	type candidate struct {
		userID uuid.UUID
		raw    []byte
	}
	candidates, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (candidate, error) {
		var c candidate
		err := row.Scan(&c.userID, &c.raw)
		return c, err
	})
	if err != nil {
		return nil, 0, fmt.Errorf("scan restore candidates: %w", err)
	}

	var restored []RestoreResult
	skipped := 0
	for _, c := range candidates {
		if c.raw == nil {
			skipped++
			continue
		}
		data, err := decodeData(c.raw)
		if err != nil {
			return restored, skipped, fmt.Errorf("decode history for %s: %w", c.userID, err)
		}
		doc, changed, err := r.Mutate(ctx, c.userID, schema, ReasonRestore, func(Doc, bool, bool) (map[string]any, error) {
			return data, nil
		})
		if err != nil {
			return restored, skipped, fmt.Errorf("restore %s: %w", c.userID, err)
		}
		restored = append(restored, RestoreResult{Doc: doc, Changed: changed})
	}
	return restored, skipped, nil
}

const sectionsSelect = `
	SELECT DISTINCT ON (user_id) user_id, rev, updated_at,
		COALESCE((SELECT jsonb_object_agg(k, data -> k) FROM unnest($1::text[]) AS k WHERE data ? k), '{}'::jsonb)
	FROM user_settings
`

func scanSectionsRows(rows pgx.Rows) ([]SectionsRow, error) {
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (SectionsRow, error) {
		var s SectionsRow
		var raw []byte
		if err := row.Scan(&s.UserID, &s.Rev, &s.UpdatedAt, &raw); err != nil {
			return s, err
		}
		data, err := decodeData(raw)
		s.Data = data
		return s, err
	})
}

func (r *SettingsRepo) ListSections(ctx context.Context, sections []string, after uuid.UUID, limit int) ([]SectionsRow, error) {
	rows, err := r.pool.Query(ctx, sectionsSelect+`
		WHERE user_id > $2
		ORDER BY user_id, updated_at DESC
		LIMIT $3
	`, sections, after, limit)
	if err != nil {
		return nil, fmt.Errorf("select sections: %w", err)
	}
	return scanSectionsRows(rows)
}

func (r *SettingsRepo) UserSections(ctx context.Context, userID uuid.UUID, sections []string) (SectionsRow, bool, error) {
	rows, err := r.pool.Query(ctx, sectionsSelect+`
		WHERE user_id = $2
		ORDER BY user_id, updated_at DESC
	`, sections, userID)
	if err != nil {
		return SectionsRow{}, false, fmt.Errorf("select user sections: %w", err)
	}
	list, err := scanSectionsRows(rows)
	if err != nil || len(list) == 0 {
		return SectionsRow{}, false, err
	}
	return list[0], true, nil
}
