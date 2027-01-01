package database

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	TrendDirectionCrossUp   = "cross_up"
	TrendDirectionCrossDown = "cross_down"
)

var ErrTrendAlertNotFound = errors.New("trend alert not found")

type TrendAlert struct {
	ID                 uuid.UUID
	UserID             uuid.UUID
	Exchange           string
	Market             string
	Symbol             string
	T1                 int64
	P1                 float64
	T2                 int64
	P2                 float64
	Direction          string
	Status             string
	TriggeredAt        *time.Time
	TriggeredPrice     *float64
	TriggeredLineValue *float64
	CreatedAt          time.Time
}

type TrendAlertsRepo struct {
	pool *pgxpool.Pool
}

func NewTrendAlertsRepo(pool *pgxpool.Pool) *TrendAlertsRepo {
	return &TrendAlertsRepo{pool: pool}
}

func (r *TrendAlertsRepo) Insert(ctx context.Context, a TrendAlert) (TrendAlert, error) {
	err := r.pool.QueryRow(ctx, `
			INSERT INTO trend_alerts (user_id, exchange, market, symbol, t1, p1, t2, p2, direction, status)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			RETURNING id, created_at`,
		a.UserID, a.Exchange, a.Market, a.Symbol, a.T1, a.P1, a.T2, a.P2, a.Direction, StatusActive,
	).Scan(&a.ID, &a.CreatedAt)
	if err != nil {
		return TrendAlert{}, err
	}
	a.Status = StatusActive
	return a, nil
}

func (r *TrendAlertsRepo) GetByID(ctx context.Context, id uuid.UUID) (TrendAlert, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT id, user_id, exchange, market, symbol, t1, p1, t2, p2, direction, status,
			triggered_at, triggered_price, triggered_line_value, created_at
		FROM trend_alerts WHERE id = $1`, id,
	)
	var a TrendAlert
	err := row.Scan(
		&a.ID, &a.UserID, &a.Exchange, &a.Market, &a.Symbol,
		&a.T1, &a.P1, &a.T2, &a.P2, &a.Direction,
		&a.Status, &a.TriggeredAt, &a.TriggeredPrice, &a.TriggeredLineValue, &a.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return TrendAlert{}, ErrTrendAlertNotFound
	}
	return a, err
}

func (r *TrendAlertsRepo) ListByUser(ctx context.Context, f ListFilter) ([]TrendAlert, error) {
	conds := []string{"user_id = $1"}
	args := []any{f.UserID}
	idx := 2

	if f.Status != "" {
		conds = append(conds, fmt.Sprintf("status = $%d", idx))
		args = append(args, f.Status)
		idx++
	}
	if f.Cursor != nil {
		conds = append(conds, fmt.Sprintf("created_at < $%d", idx))
		args = append(args, *f.Cursor)
		idx++
	}

	query := `SELECT id, user_id, exchange, market, symbol, t1, p1, t2, p2, direction, status,
			triggered_at, triggered_price, triggered_line_value, created_at
		FROM trend_alerts WHERE ` + strings.Join(conds, " AND ") +
		` ORDER BY created_at DESC LIMIT $` + fmt.Sprintf("%d", idx)
	args = append(args, f.Limit)

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []TrendAlert
	for rows.Next() {
		var a TrendAlert
		if err := rows.Scan(
			&a.ID, &a.UserID, &a.Exchange, &a.Market, &a.Symbol,
			&a.T1, &a.P1, &a.T2, &a.P2, &a.Direction,
			&a.Status, &a.TriggeredAt, &a.TriggeredPrice, &a.TriggeredLineValue, &a.CreatedAt,
		); err != nil {
			return nil, err
		}
		result = append(result, a)
	}
	return result, rows.Err()
}

func (r *TrendAlertsRepo) ListActive(ctx context.Context) ([]TrendAlert, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, user_id, exchange, market, symbol, t1, p1, t2, p2, direction, status,
			triggered_at, triggered_price, triggered_line_value, created_at
		FROM trend_alerts WHERE status = $1`, StatusActive,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []TrendAlert
	for rows.Next() {
		var a TrendAlert
		if err := rows.Scan(
			&a.ID, &a.UserID, &a.Exchange, &a.Market, &a.Symbol,
			&a.T1, &a.P1, &a.T2, &a.P2, &a.Direction,
			&a.Status, &a.TriggeredAt, &a.TriggeredPrice, &a.TriggeredLineValue, &a.CreatedAt,
		); err != nil {
			return nil, err
		}
		result = append(result, a)
	}
	return result, rows.Err()
}

func (r *TrendAlertsRepo) Update(ctx context.Context, id, userID uuid.UUID, t1 int64, p1 float64, t2 int64, p2 float64, direction string) (TrendAlert, error) {
	row := r.pool.QueryRow(ctx, `
		UPDATE trend_alerts SET t1 = $1, p1 = $2, t2 = $3, p2 = $4, direction = $5
		WHERE id = $6 AND user_id = $7 AND status = $8
		RETURNING id, user_id, exchange, market, symbol, t1, p1, t2, p2, direction, status,
			triggered_at, triggered_price, triggered_line_value, created_at`,
		t1, p1, t2, p2, direction, id, userID, StatusActive,
	)
	var a TrendAlert
	err := row.Scan(
		&a.ID, &a.UserID, &a.Exchange, &a.Market, &a.Symbol,
		&a.T1, &a.P1, &a.T2, &a.P2, &a.Direction,
		&a.Status, &a.TriggeredAt, &a.TriggeredPrice, &a.TriggeredLineValue, &a.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return TrendAlert{}, ErrTrendAlertNotFound
	}
	return a, err
}

func (r *TrendAlertsRepo) MarkTriggered(ctx context.Context, id uuid.UUID, triggeredPrice, lineValue float64) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE trend_alerts SET status = $1, triggered_at = now(), triggered_price = $2, triggered_line_value = $3
		WHERE id = $4 AND status = $5`,
		StatusTriggered, triggeredPrice, lineValue, id, StatusActive,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrTrendAlertNotFound
	}
	return nil
}

func (r *TrendAlertsRepo) Delete(ctx context.Context, id, userID uuid.UUID) (TrendAlert, error) {
	row := r.pool.QueryRow(ctx, `
		DELETE FROM trend_alerts WHERE id = $1 AND user_id = $2
		RETURNING id, user_id, exchange, market, symbol, t1, p1, t2, p2, direction, status,
			triggered_at, triggered_price, triggered_line_value, created_at`,
		id, userID,
	)
	var a TrendAlert
	err := row.Scan(
		&a.ID, &a.UserID, &a.Exchange, &a.Market, &a.Symbol,
		&a.T1, &a.P1, &a.T2, &a.P2, &a.Direction,
		&a.Status, &a.TriggeredAt, &a.TriggeredPrice, &a.TriggeredLineValue, &a.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return TrendAlert{}, ErrTrendAlertNotFound
	}
	return a, err
}

func (r *TrendAlertsRepo) DeleteAllActive(ctx context.Context, userID uuid.UUID) ([]TrendAlert, error) {
	rows, err := r.pool.Query(ctx, `
		DELETE FROM trend_alerts WHERE user_id = $1 AND status = $2
		RETURNING id, user_id, exchange, market, symbol, t1, p1, t2, p2, direction, status,
			triggered_at, triggered_price, triggered_line_value, created_at`,
		userID, StatusActive,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []TrendAlert
	for rows.Next() {
		var a TrendAlert
		if err := rows.Scan(
			&a.ID, &a.UserID, &a.Exchange, &a.Market, &a.Symbol,
			&a.T1, &a.P1, &a.T2, &a.P2, &a.Direction,
			&a.Status, &a.TriggeredAt, &a.TriggeredPrice, &a.TriggeredLineValue, &a.CreatedAt,
		); err != nil {
			return nil, err
		}
		result = append(result, a)
	}
	return result, rows.Err()
}
