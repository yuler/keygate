package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/yuler/keygate/internal/crypto"
	"github.com/yuler/keygate/internal/providers"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrConflict      = errors.New("conflict")
	ErrInvalidInput  = errors.New("invalid input")
	ErrUnauthorized  = errors.New("unauthorized")
	ErrCircuitOpen   = errors.New("circuit open")
	ErrQuotaExceeded = errors.New("quota exceeded")
	ErrNoUpstream    = errors.New("no healthy upstream key")
)

type Store struct {
	db     *sql.DB
	secret string
}

func New(db *sql.DB, secret string) *Store {
	return &Store{db: db, secret: secret}
}

func (s *Store) DB() *sql.DB { return s.db }

func nowUTC() time.Time { return time.Now().UTC() }

func parseTime(v string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, v)
	if err != nil {
		t, err = time.Parse("2006-01-02 15:04:05", v)
		if err != nil {
			return time.Time{}
		}
	}
	return t.UTC()
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func nullTime(v sql.NullString) *time.Time {
	if !v.Valid || v.String == "" {
		return nil
	}
	t := parseTime(v.String)
	return &t
}

// ---------- Apps ----------

type CreateAppInput struct {
	Name        string
	Description string
	Provider    string
	Quota       Quota
}

func (s *Store) CreateApp(ctx context.Context, in CreateAppInput) (App, Quota, error) {
	if strings.TrimSpace(in.Name) == "" {
		return App{}, Quota{}, fmt.Errorf("%w: name required", ErrInvalidInput)
	}
	if !providers.Valid(in.Provider) {
		return App{}, Quota{}, fmt.Errorf("%w: provider", ErrInvalidInput)
	}
	id, err := crypto.RandomToken("app_", 8)
	if err != nil {
		return App{}, Quota{}, err
	}
	ts := nowUTC()
	app := App{
		ID: id, Name: strings.TrimSpace(in.Name), Description: strings.TrimSpace(in.Description),
		Provider: in.Provider, Status: "active", CreatedAt: ts, UpdatedAt: ts,
	}
	q := in.Quota
	q.AppID = id
	q.UpdatedAt = ts

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return App{}, Quota{}, err
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(ctx, `INSERT INTO apps(id,name,description,provider,status,circuit_reason,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?)`,
		app.ID, app.Name, app.Description, app.Provider, app.Status, "", formatTime(ts), formatTime(ts))
	if err != nil {
		if isUnique(err) {
			return App{}, Quota{}, fmt.Errorf("%w: app name", ErrConflict)
		}
		return App{}, Quota{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO app_quotas(
		app_id,daily_token_limit,monthly_token_limit,daily_cost_limit_usd,monthly_cost_limit_usd,
		daily_request_limit,monthly_request_limit,updated_at)
		VALUES(?,?,?,?,?,?,?,?)`,
		q.AppID, q.DailyTokenLimit, q.MonthlyTokenLimit, q.DailyCostLimitUSD, q.MonthlyCostLimitUSD,
		q.DailyRequestLimit, q.MonthlyRequestLimit, formatTime(ts))
	if err != nil {
		return App{}, Quota{}, err
	}
	if err := tx.Commit(); err != nil {
		return App{}, Quota{}, err
	}
	return app, q, nil
}

func (s *Store) ListApps(ctx context.Context) ([]App, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,name,description,provider,status,circuit_reason,created_at,updated_at FROM apps ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []App
	for rows.Next() {
		var a App
		var cAt, uAt string
		if err := rows.Scan(&a.ID, &a.Name, &a.Description, &a.Provider, &a.Status, &a.CircuitReason, &cAt, &uAt); err != nil {
			return nil, err
		}
		a.CreatedAt = parseTime(cAt)
		a.UpdatedAt = parseTime(uAt)
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) GetApp(ctx context.Context, id string) (App, error) {
	var a App
	var cAt, uAt string
	err := s.db.QueryRowContext(ctx, `SELECT id,name,description,provider,status,circuit_reason,created_at,updated_at FROM apps WHERE id=?`, id).
		Scan(&a.ID, &a.Name, &a.Description, &a.Provider, &a.Status, &a.CircuitReason, &cAt, &uAt)
	if errors.Is(err, sql.ErrNoRows) {
		return App{}, ErrNotFound
	}
	if err != nil {
		return App{}, err
	}
	a.CreatedAt = parseTime(cAt)
	a.UpdatedAt = parseTime(uAt)
	return a, nil
}

type UpdateAppInput struct {
	Name          *string
	Description   *string
	Provider      *string
	Status        *string
	CircuitReason *string
}

func (s *Store) UpdateApp(ctx context.Context, id string, in UpdateAppInput) (App, error) {
	app, err := s.GetApp(ctx, id)
	if err != nil {
		return App{}, err
	}
	if in.Name != nil {
		app.Name = strings.TrimSpace(*in.Name)
	}
	if in.Description != nil {
		app.Description = strings.TrimSpace(*in.Description)
	}
	if in.Provider != nil {
		if !providers.Valid(*in.Provider) {
			return App{}, fmt.Errorf("%w: provider", ErrInvalidInput)
		}
		app.Provider = *in.Provider
	}
	if in.Status != nil {
		switch *in.Status {
		case "active", "disabled", "circuit_open":
			app.Status = *in.Status
		default:
			return App{}, fmt.Errorf("%w: status", ErrInvalidInput)
		}
	}
	if in.CircuitReason != nil {
		app.CircuitReason = *in.CircuitReason
	}
	app.UpdatedAt = nowUTC()
	_, err = s.db.ExecContext(ctx, `UPDATE apps SET name=?, description=?, provider=?, status=?, circuit_reason=?, updated_at=? WHERE id=?`,
		app.Name, app.Description, app.Provider, app.Status, app.CircuitReason, formatTime(app.UpdatedAt), id)
	if err != nil {
		if isUnique(err) {
			return App{}, fmt.Errorf("%w: app name", ErrConflict)
		}
		return App{}, err
	}
	return app, nil
}

func (s *Store) DeleteApp(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM apps WHERE id=?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) GetQuota(ctx context.Context, appID string) (Quota, error) {
	var q Quota
	var uAt string
	err := s.db.QueryRowContext(ctx, `SELECT app_id,daily_token_limit,monthly_token_limit,daily_cost_limit_usd,monthly_cost_limit_usd,
		daily_request_limit,monthly_request_limit,updated_at FROM app_quotas WHERE app_id=?`, appID).
		Scan(&q.AppID, &q.DailyTokenLimit, &q.MonthlyTokenLimit, &q.DailyCostLimitUSD, &q.MonthlyCostLimitUSD,
			&q.DailyRequestLimit, &q.MonthlyRequestLimit, &uAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Quota{}, ErrNotFound
	}
	if err != nil {
		return Quota{}, err
	}
	q.UpdatedAt = parseTime(uAt)
	return q, nil
}

func (s *Store) UpsertQuota(ctx context.Context, q Quota) (Quota, error) {
	q.UpdatedAt = nowUTC()
	_, err := s.db.ExecContext(ctx, `INSERT INTO app_quotas(
		app_id,daily_token_limit,monthly_token_limit,daily_cost_limit_usd,monthly_cost_limit_usd,
		daily_request_limit,monthly_request_limit,updated_at)
		VALUES(?,?,?,?,?,?,?,?)
		ON CONFLICT(app_id) DO UPDATE SET
		daily_token_limit=excluded.daily_token_limit,
		monthly_token_limit=excluded.monthly_token_limit,
		daily_cost_limit_usd=excluded.daily_cost_limit_usd,
		monthly_cost_limit_usd=excluded.monthly_cost_limit_usd,
		daily_request_limit=excluded.daily_request_limit,
		monthly_request_limit=excluded.monthly_request_limit,
		updated_at=excluded.updated_at`,
		q.AppID, q.DailyTokenLimit, q.MonthlyTokenLimit, q.DailyCostLimitUSD, q.MonthlyCostLimitUSD,
		q.DailyRequestLimit, q.MonthlyRequestLimit, formatTime(q.UpdatedAt))
	if err != nil {
		return Quota{}, err
	}
	return q, nil
}

func (s *Store) SetCircuit(ctx context.Context, appID, status, reason string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE apps SET status=?, circuit_reason=?, updated_at=? WHERE id=?`,
		status, reason, formatTime(nowUTC()), appID)
	return err
}

func isUnique(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "unique")
}
