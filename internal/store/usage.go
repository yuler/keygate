package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/yuler/keygate/internal/crypto"
)

type UsageRecord struct {
	AppID            string
	VirtualKeyID     string
	UpstreamKeyID    string
	Provider         string
	Model            string
	Method           string
	Path             string
	StatusCode       int
	Stream           bool
	PromptTokens     int64
	CompletionTokens int64
	TotalTokens      int64
	CostUSD          float64
	LatencyMS        int64
	Error            string
	At               time.Time
}

func (s *Store) RecordUsageAsync(rec UsageRecord) {
	go func() {
		_ = s.RecordUsage(context.Background(), rec)
	}()
}

func (s *Store) RecordUsage(ctx context.Context, rec UsageRecord) error {
	if rec.At.IsZero() {
		rec.At = nowUTC()
	}
	id, err := crypto.RandomToken("req_", 10)
	if err != nil {
		return err
	}
	stream := 0
	if rec.Stream {
		stream = 1
	}
	success := 0
	failure := 0
	if rec.StatusCode >= 200 && rec.StatusCode < 400 && rec.Error == "" {
		success = 1
	} else {
		failure = 1
	}
	day := rec.At.UTC().Format("2006-01-02")
	month := rec.At.UTC().Format("2006-01")

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(ctx, `INSERT INTO request_logs(
		id,app_id,virtual_key_id,upstream_key_id,provider,model,method,path,status_code,stream,
		prompt_tokens,completion_tokens,total_tokens,cost_usd,latency_ms,error,created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		id, rec.AppID, rec.VirtualKeyID, rec.UpstreamKeyID, rec.Provider, rec.Model, rec.Method, rec.Path,
		rec.StatusCode, stream, rec.PromptTokens, rec.CompletionTokens, rec.TotalTokens, rec.CostUSD,
		rec.LatencyMS, trimErr(rec.Error), formatTime(rec.At))
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `INSERT INTO usage_daily(app_id,day,request_count,success_count,failure_count,prompt_tokens,completion_tokens,total_tokens,cost_usd)
		VALUES(?,?,1,?,?,?,?,?,?)
		ON CONFLICT(app_id,day) DO UPDATE SET
		request_count=request_count+1,
		success_count=success_count+excluded.success_count,
		failure_count=failure_count+excluded.failure_count,
		prompt_tokens=prompt_tokens+excluded.prompt_tokens,
		completion_tokens=completion_tokens+excluded.completion_tokens,
		total_tokens=total_tokens+excluded.total_tokens,
		cost_usd=cost_usd+excluded.cost_usd`,
		rec.AppID, day, success, failure, rec.PromptTokens, rec.CompletionTokens, rec.TotalTokens, rec.CostUSD)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `INSERT INTO usage_monthly(app_id,month,request_count,success_count,failure_count,prompt_tokens,completion_tokens,total_tokens,cost_usd)
		VALUES(?,?,1,?,?,?,?,?,?)
		ON CONFLICT(app_id,month) DO UPDATE SET
		request_count=request_count+1,
		success_count=success_count+excluded.success_count,
		failure_count=failure_count+excluded.failure_count,
		prompt_tokens=prompt_tokens+excluded.prompt_tokens,
		completion_tokens=completion_tokens+excluded.completion_tokens,
		total_tokens=total_tokens+excluded.total_tokens,
		cost_usd=cost_usd+excluded.cost_usd`,
		rec.AppID, month, success, failure, rec.PromptTokens, rec.CompletionTokens, rec.TotalTokens, rec.CostUSD)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) GetUsageDaily(ctx context.Context, appID, day string) (UsageBucket, error) {
	var u UsageBucket
	err := s.db.QueryRowContext(ctx, `SELECT app_id,day,request_count,success_count,failure_count,prompt_tokens,completion_tokens,total_tokens,cost_usd
		FROM usage_daily WHERE app_id=? AND day=?`, appID, day).
		Scan(&u.AppID, &u.Period, &u.RequestCount, &u.SuccessCount, &u.FailureCount, &u.PromptTokens, &u.CompletionTokens, &u.TotalTokens, &u.CostUSD)
	if err == sql.ErrNoRows {
		return UsageBucket{AppID: appID, Period: day}, nil
	}
	return u, err
}

func (s *Store) GetUsageMonthly(ctx context.Context, appID, month string) (UsageBucket, error) {
	var u UsageBucket
	err := s.db.QueryRowContext(ctx, `SELECT app_id,month,request_count,success_count,failure_count,prompt_tokens,completion_tokens,total_tokens,cost_usd
		FROM usage_monthly WHERE app_id=? AND month=?`, appID, month).
		Scan(&u.AppID, &u.Period, &u.RequestCount, &u.SuccessCount, &u.FailureCount, &u.PromptTokens, &u.CompletionTokens, &u.TotalTokens, &u.CostUSD)
	if err == sql.ErrNoRows {
		return UsageBucket{AppID: appID, Period: month}, nil
	}
	return u, err
}

func (s *Store) ListUsageDaily(ctx context.Context, appID string, limit int) ([]UsageBucket, error) {
	if limit <= 0 {
		limit = 30
	}
	q := `SELECT app_id,day,request_count,success_count,failure_count,prompt_tokens,completion_tokens,total_tokens,cost_usd FROM usage_daily`
	args := []any{}
	if appID != "" {
		q += ` WHERE app_id=?`
		args = append(args, appID)
	}
	q += ` ORDER BY day DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UsageBucket
	for rows.Next() {
		var u UsageBucket
		if err := rows.Scan(&u.AppID, &u.Period, &u.RequestCount, &u.SuccessCount, &u.FailureCount, &u.PromptTokens, &u.CompletionTokens, &u.TotalTokens, &u.CostUSD); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) ListRecentRequests(ctx context.Context, appID string, limit int) ([]RequestLog, error) {
	if limit <= 0 {
		limit = 50
	}
	q := `SELECT id,app_id,virtual_key_id,upstream_key_id,provider,model,method,path,status_code,stream,
		prompt_tokens,completion_tokens,total_tokens,cost_usd,latency_ms,error,created_at FROM request_logs`
	args := []any{}
	if appID != "" {
		q += ` WHERE app_id=?`
		args = append(args, appID)
	}
	q += ` ORDER BY created_at DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RequestLog
	for rows.Next() {
		var r RequestLog
		var stream int
		var cAt string
		if err := rows.Scan(&r.ID, &r.AppID, &r.VirtualKeyID, &r.UpstreamKeyID, &r.Provider, &r.Model, &r.Method, &r.Path,
			&r.StatusCode, &stream, &r.PromptTokens, &r.CompletionTokens, &r.TotalTokens, &r.CostUSD, &r.LatencyMS, &r.Error, &cAt); err != nil {
			return nil, err
		}
		r.Stream = stream == 1
		r.CreatedAt = parseTime(cAt)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) Overview(ctx context.Context) (DashboardOverview, error) {
	var o DashboardOverview
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM apps`).Scan(&o.Apps)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM apps WHERE status='active'`).Scan(&o.ActiveApps)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM apps WHERE status='circuit_open'`).Scan(&o.CircuitOpenApps)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM virtual_keys WHERE status='active'`).Scan(&o.VirtualKeys)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM upstream_keys`).Scan(&o.UpstreamKeys)
	day := nowUTC().Format("2006-01-02")
	var req, ok, fail, tokens int64
	var cost float64
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(request_count),0), COALESCE(SUM(success_count),0), COALESCE(SUM(failure_count),0),
		COALESCE(SUM(total_tokens),0), COALESCE(SUM(cost_usd),0) FROM usage_daily WHERE day=?`, day).
		Scan(&req, &ok, &fail, &tokens, &cost)
	if err != nil {
		return o, err
	}
	o.RequestsToday = req
	o.TokensToday = tokens
	o.CostTodayUSD = cost
	if req > 0 {
		o.FailureRateToday = float64(fail) / float64(req)
	}
	return o, nil
}
