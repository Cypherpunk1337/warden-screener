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
	StatusActive    = "active"
	StatusTriggered = "triggered"
)

var ErrAlertNotFound = errors.New("alert not found")

type Alert struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	Exchange       string
	Market         string
	Symbol         string
	Price          float64
	Status         string
	TriggeredAt    *time.Time
	TriggeredPrice *float64
	CreatedAt      time.Time
}

type AlertsRepo struct {
	pool *pgxpool.Pool
}

func NewAlertsRepo(pool *pgxpool.Pool) *AlertsRepo {
	return &AlertsRepo{pool: pool}
}

func (r *AlertsRepo) Insert(ctx context.Context, a Alert) (Alert, error) {
	err := r.pool.QueryRow(ctx, `
			INSERT INTO alerts (user_id, exchange, market, symbol, price, status)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id, created_at`,
		a.UserID, a.Exchange, a.Market, a.Symbol, a.Price, StatusActive,
	).Scan(&a.ID, &a.CreatedAt)
	if err != nil {
		return Alert{}, err
	}
	a.Status = StatusActive
	return a, nil
}

func (r *AlertsRepo) GetByID(ctx context.Context, id uuid.UUID) (Alert, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT id, user_id, exchange, market, symbol, price, status, triggered_at, triggered_price, created_at
		FROM alerts WHERE id = $1`, id,
	)
	var a Alert
	err := row.Scan(
		&a.ID, &a.UserID, &a.Exchange, &a.Market, &a.Symbol, &a.Price,
		&a.Status, &a.TriggeredAt, &a.TriggeredPrice, &a.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Alert{}, ErrAlertNotFound
	}
	return a, err
}

type ListFilter struct {
	UserID uuid.UUID
	Status string
	Limit  int
	Cursor *time.Time
}

func (r *AlertsRepo) ListByUser(ctx context.Context, f ListFilter) ([]Alert, error) {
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

	query := `SELECT id, user_id, exchange, market, symbol, price, status, triggered_at, triggered_price, created_at
		FROM alerts WHERE ` + strings.Join(conds, " AND ") +
		` ORDER BY created_at DESC LIMIT $` + fmt.Sprintf("%d", idx)
	args = append(args, f.Limit)

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []Alert
	for rows.Next() {
		var a Alert
		if err := rows.Scan(
			&a.ID, &a.UserID, &a.Exchange, &a.Market, &a.Symbol, &a.Price,
			&a.Status, &a.TriggeredAt, &a.TriggeredPrice, &a.CreatedAt,
		); err != nil {
			return nil, err
		}
		result = append(result, a)
	}
	return result, rows.Err()
}

const countActiveTotalSQL = `
	SELECT
		(SELECT COUNT(*) FROM alerts WHERE user_id = $1 AND status = $2) +
		(SELECT COUNT(*) FROM trend_alerts WHERE user_id = $1 AND status = $2)`

func (r *AlertsRepo) CountActiveTotal(ctx context.Context, userID uuid.UUID) (int, error) {
	var count int
	err := r.pool.QueryRow(ctx, countActiveTotalSQL, userID, StatusActive).Scan(&count)
	return count, err
}

func (r *AlertsRepo) ListActive(ctx context.Context) ([]Alert, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, user_id, exchange, market, symbol, price, status, triggered_at, triggered_price, created_at
		FROM alerts WHERE status = $1`, StatusActive,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []Alert
	for rows.Next() {
		var a Alert
		if err := rows.Scan(
			&a.ID, &a.UserID, &a.Exchange, &a.Market, &a.Symbol, &a.Price,
			&a.Status, &a.TriggeredAt, &a.TriggeredPrice, &a.CreatedAt,
		); err != nil {
			return nil, err
		}
		result = append(result, a)
	}
	return result, rows.Err()
}

func (r *AlertsRepo) MarkTriggered(ctx context.Context, id uuid.UUID, triggeredPrice float64) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE alerts SET status = $1, triggered_at = now(), triggered_price = $2
		WHERE id = $3 AND status = $4`,
		StatusTriggered, triggeredPrice, id, StatusActive,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrAlertNotFound
	}
	return nil
}

func (r *AlertsRepo) Update(ctx context.Context, id, userID uuid.UUID, price float64) (Alert, error) {
	row := r.pool.QueryRow(ctx, `
		UPDATE alerts SET price = $1
		WHERE id = $2 AND user_id = $3 AND status = $4
		RETURNING id, user_id, exchange, market, symbol, price, status, triggered_at, triggered_price, created_at`,
		price, id, userID, StatusActive,
	)
	var a Alert
	err := row.Scan(
		&a.ID, &a.UserID, &a.Exchange, &a.Market, &a.Symbol, &a.Price,
		&a.Status, &a.TriggeredAt, &a.TriggeredPrice, &a.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Alert{}, ErrAlertNotFound
	}
	return a, err
}

func (r *AlertsRepo) Delete(ctx context.Context, id, userID uuid.UUID) (Alert, error) {
	row := r.pool.QueryRow(ctx, `
		DELETE FROM alerts WHERE id = $1 AND user_id = $2
		RETURNING id, user_id, exchange, market, symbol, price, status, triggered_at, triggered_price, created_at`,
		id, userID,
	)
	var a Alert
	err := row.Scan(
		&a.ID, &a.UserID, &a.Exchange, &a.Market, &a.Symbol, &a.Price,
		&a.Status, &a.TriggeredAt, &a.TriggeredPrice, &a.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Alert{}, ErrAlertNotFound
	}
	return a, err
}

func (r *AlertsRepo) DeleteAllActive(ctx context.Context, userID uuid.UUID) ([]Alert, error) {
	rows, err := r.pool.Query(ctx, `
		DELETE FROM alerts WHERE user_id = $1 AND status = $2
		RETURNING id, user_id, exchange, market, symbol, price, status, triggered_at, triggered_price, created_at`,
		userID, StatusActive,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []Alert
	for rows.Next() {
		var a Alert
		if err := rows.Scan(
			&a.ID, &a.UserID, &a.Exchange, &a.Market, &a.Symbol, &a.Price,
			&a.Status, &a.TriggeredAt, &a.TriggeredPrice, &a.CreatedAt,
		); err != nil {
			return nil, err
		}
		result = append(result, a)
	}
	return result, rows.Err()
}
