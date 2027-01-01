package database

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrCustomAlertNotFound = errors.New("custom alert not found")

type CustomCondition struct {
	Metric    string  `json:"metric"`
	Window    string  `json:"window"`
	Op        string  `json:"op"`
	Value     float64 `json:"value"`
	Direction string  `json:"direction,omitempty"`
}

type CustomAlert struct {
	ID              uuid.UUID
	UserID          uuid.UUID
	Name            string
	Markets         []string
	BaseAssets      []string
	ExcludedAssets  []string
	Logic           string
	Conditions      []CustomCondition
	MinVolume24hUSD float64
	CooldownSec     int
	TelegramEnabled bool
	TgChartEnabled  bool
	TgChartInterval string
	SoundID         string
	RepeatActive    bool
	OpenTigerTrade  bool
	OpenVataga      bool
	LinkGroup       string
	Enabled         bool
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type CustomAlertsRepo struct {
	pool *pgxpool.Pool
}

func NewCustomAlertsRepo(pool *pgxpool.Pool) *CustomAlertsRepo {
	return &CustomAlertsRepo{pool: pool}
}

const customAlertColumns = `id, user_id, name, markets, base_assets, excluded_base_assets, logic, conditions,
	min_volume24h_usd, cooldown_sec, telegram_enabled, sound_id, repeat_while_active,
	open_tigertrade, open_vataga, tigertrade_link_group, enabled, created_at, updated_at,
	tg_chart_enabled, tg_chart_interval`

func scanCustomAlert(row pgx.Row) (CustomAlert, error) {
	var a CustomAlert
	var conditions []byte
	err := row.Scan(&a.ID, &a.UserID, &a.Name, &a.Markets, &a.BaseAssets, &a.ExcludedAssets, &a.Logic, &conditions,
		&a.MinVolume24hUSD, &a.CooldownSec, &a.TelegramEnabled, &a.SoundID, &a.RepeatActive,
		&a.OpenTigerTrade, &a.OpenVataga, &a.LinkGroup, &a.Enabled, &a.CreatedAt, &a.UpdatedAt,
		&a.TgChartEnabled, &a.TgChartInterval)
	if err != nil {
		return CustomAlert{}, err
	}
	if err := json.Unmarshal(conditions, &a.Conditions); err != nil {
		return CustomAlert{}, err
	}
	return a, nil
}

func (r *CustomAlertsRepo) Insert(ctx context.Context, a CustomAlert) (CustomAlert, error) {
	conditions, err := json.Marshal(a.Conditions)
	if err != nil {
		return CustomAlert{}, err
	}

	row := r.pool.QueryRow(ctx, `
			INSERT INTO custom_alerts (user_id, name, markets, base_assets, excluded_base_assets, logic, conditions,
				min_volume24h_usd, cooldown_sec, telegram_enabled, sound_id, repeat_while_active,
				open_tigertrade, open_vataga, tigertrade_link_group, enabled, tg_chart_enabled, tg_chart_interval)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
			RETURNING `+customAlertColumns,
		a.UserID, a.Name, a.Markets, a.BaseAssets, a.ExcludedAssets, a.Logic, conditions,
		a.MinVolume24hUSD, a.CooldownSec, a.TelegramEnabled, a.SoundID, a.RepeatActive,
		a.OpenTigerTrade, a.OpenVataga, a.LinkGroup, a.Enabled, a.TgChartEnabled, a.TgChartInterval,
	)
	created, err := scanCustomAlert(row)
	if err != nil {
		return CustomAlert{}, err
	}
	return created, nil
}

func (r *CustomAlertsRepo) Update(ctx context.Context, id, userID uuid.UUID, a CustomAlert) (CustomAlert, error) {
	conditions, err := json.Marshal(a.Conditions)
	if err != nil {
		return CustomAlert{}, err
	}

	row := r.pool.QueryRow(ctx, `
			UPDATE custom_alerts
			SET name = $3, markets = $4, base_assets = $5, excluded_base_assets = $6, logic = $7, conditions = $8,
				min_volume24h_usd = $9, cooldown_sec = $10, telegram_enabled = $11, sound_id = $12,
				repeat_while_active = $13, open_tigertrade = $14, open_vataga = $15,
				tigertrade_link_group = $16, enabled = $17,
				tg_chart_enabled = $18, tg_chart_interval = $19,
				updated_at = now()
			WHERE id = $1 AND user_id = $2
			RETURNING `+customAlertColumns,
		id, userID, a.Name, a.Markets, a.BaseAssets, a.ExcludedAssets, a.Logic, conditions,
		a.MinVolume24hUSD, a.CooldownSec, a.TelegramEnabled, a.SoundID, a.RepeatActive,
		a.OpenTigerTrade, a.OpenVataga, a.LinkGroup, a.Enabled, a.TgChartEnabled, a.TgChartInterval,
	)
	updated, err := scanCustomAlert(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return CustomAlert{}, ErrCustomAlertNotFound
	}
	if err != nil {
		return CustomAlert{}, err
	}
	return updated, nil
}

func (r *CustomAlertsRepo) Delete(ctx context.Context, id, userID uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM custom_alerts WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrCustomAlertNotFound
	}
	return nil
}

func (r *CustomAlertsRepo) ListByUser(ctx context.Context, userID uuid.UUID) ([]CustomAlert, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+customAlertColumns+`
		FROM custom_alerts WHERE user_id = $1 ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []CustomAlert
	for rows.Next() {
		a, err := scanCustomAlert(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *CustomAlertsRepo) ListEnabled(ctx context.Context) ([]CustomAlert, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+customAlertColumns+`
		FROM custom_alerts WHERE enabled = TRUE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []CustomAlert
	for rows.Next() {
		a, err := scanCustomAlert(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

type WindowCoverage struct {
	Market     string
	Window     string
	Incomplete bool
}

func (r *CustomAlertsRepo) SaveCoverage(ctx context.Context, rows []WindowCoverage) error {
	for _, c := range rows {
		_, err := r.pool.Exec(ctx, `
			INSERT INTO window_coverage (market, window_name, incomplete, updated_at)
			VALUES ($1, $2, $3, now())
			ON CONFLICT (market, window_name) DO UPDATE SET incomplete = EXCLUDED.incomplete, updated_at = now()`,
			c.Market, c.Window, c.Incomplete)
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *CustomAlertsRepo) ListCoverage(ctx context.Context) ([]WindowCoverage, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT market, window_name, incomplete FROM window_coverage
		WHERE updated_at > now() - interval '10 minutes'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []WindowCoverage
	for rows.Next() {
		var c WindowCoverage
		if err := rows.Scan(&c.Market, &c.Window, &c.Incomplete); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
