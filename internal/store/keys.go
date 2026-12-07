package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/yuler/keygate/internal/crypto"
	"github.com/yuler/keygate/internal/providers"
)

func (s *Store) CreateVirtualKey(ctx context.Context, appID, name string) (VirtualKey, error) {
	if _, err := s.GetApp(ctx, appID); err != nil {
		return VirtualKey{}, err
	}
	raw, err := crypto.RandomToken("kg_", 24)
	if err != nil {
		return VirtualKey{}, err
	}
	id, err := crypto.RandomToken("vk_", 8)
	if err != nil {
		return VirtualKey{}, err
	}
	ts := nowUTC()
	vk := VirtualKey{
		ID: id, AppID: appID, Name: strings.TrimSpace(name),
		KeyPrefix: crypto.KeyPrefix(raw, 10), KeyHash: crypto.HashKey(raw),
		Status: "active", CreatedAt: ts, RawKey: raw,
	}
	if vk.Name == "" {
		vk.Name = "default"
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO virtual_keys(id,app_id,name,key_prefix,key_hash,status,created_at)
		VALUES(?,?,?,?,?,?,?)`,
		vk.ID, vk.AppID, vk.Name, vk.KeyPrefix, vk.KeyHash, vk.Status, formatTime(ts))
	if err != nil {
		return VirtualKey{}, err
	}
	return vk, nil
}

func (s *Store) ListVirtualKeys(ctx context.Context, appID string) ([]VirtualKey, error) {
	q := `SELECT id,app_id,name,key_prefix,key_hash,status,last_used_at,created_at,revoked_at FROM virtual_keys`
	args := []any{}
	if appID != "" {
		q += ` WHERE app_id=?`
		args = append(args, appID)
	}
	q += ` ORDER BY created_at DESC`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []VirtualKey
	for rows.Next() {
		vk, err := scanVirtualKey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, vk)
	}
	return out, rows.Err()
}

func (s *Store) RevokeVirtualKey(ctx context.Context, id string) error {
	ts := formatTime(nowUTC())
	res, err := s.db.ExecContext(ctx, `UPDATE virtual_keys SET status='revoked', revoked_at=? WHERE id=? AND status!='revoked'`, ts, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) AuthenticateVirtualKey(ctx context.Context, rawKey string) (AuthContext, error) {
	rawKey = strings.TrimSpace(rawKey)
	if rawKey == "" {
		return AuthContext{}, ErrUnauthorized
	}
	hash := crypto.HashKey(rawKey)
	var vk VirtualKey
	var lastUsed, revoked sql.NullString
	var cAt string
	err := s.db.QueryRowContext(ctx, `SELECT id,app_id,name,key_prefix,key_hash,status,last_used_at,created_at,revoked_at
		FROM virtual_keys WHERE key_hash=?`, hash).
		Scan(&vk.ID, &vk.AppID, &vk.Name, &vk.KeyPrefix, &vk.KeyHash, &vk.Status, &lastUsed, &cAt, &revoked)
	if errors.Is(err, sql.ErrNoRows) {
		return AuthContext{}, ErrUnauthorized
	}
	if err != nil {
		return AuthContext{}, err
	}
	vk.CreatedAt = parseTime(cAt)
	vk.LastUsedAt = nullTime(lastUsed)
	vk.RevokedAt = nullTime(revoked)
	if vk.Status != "active" {
		return AuthContext{}, ErrUnauthorized
	}
	app, err := s.GetApp(ctx, vk.AppID)
	if err != nil {
		return AuthContext{}, err
	}
	if app.Status == "disabled" {
		return AuthContext{}, ErrUnauthorized
	}
	quota, err := s.GetQuota(ctx, app.ID)
	if err != nil {
		return AuthContext{}, err
	}
	_, _ = s.db.ExecContext(ctx, `UPDATE virtual_keys SET last_used_at=? WHERE id=?`, formatTime(nowUTC()), vk.ID)
	return AuthContext{VirtualKey: vk, App: app, Quota: quota}, nil
}

type CreateUpstreamKeyInput struct {
	Provider string
	Name     string
	APIKey   string
	Priority int
}

func (s *Store) CreateUpstreamKey(ctx context.Context, in CreateUpstreamKeyInput) (UpstreamKey, error) {
	if !providers.Valid(in.Provider) {
		return UpstreamKey{}, fmt.Errorf("%w: provider", ErrInvalidInput)
	}
	apiKey := strings.TrimSpace(in.APIKey)
	if apiKey == "" {
		return UpstreamKey{}, fmt.Errorf("%w: api key required", ErrInvalidInput)
	}
	ct, err := crypto.Encrypt(s.secret, apiKey)
	if err != nil {
		return UpstreamKey{}, err
	}
	id, err := crypto.RandomToken("uk_", 8)
	if err != nil {
		return UpstreamKey{}, err
	}
	ts := nowUTC()
	prio := in.Priority
	if prio == 0 {
		prio = 100
	}
	uk := UpstreamKey{
		ID: id, Provider: in.Provider, Name: strings.TrimSpace(in.Name),
		KeyPrefix: crypto.KeyPrefix(apiKey, 6), KeySuffix: crypto.KeySuffix(apiKey, 4),
		KeyCiphertext: ct, Status: "active", Priority: prio, CreatedAt: ts, UpdatedAt: ts,
	}
	if uk.Name == "" {
		uk.Name = in.Provider
	}
	uk.MaskedKey = crypto.MaskKey(uk.KeyPrefix, uk.KeySuffix)
	_, err = s.db.ExecContext(ctx, `INSERT INTO upstream_keys(
		id,provider,name,key_prefix,key_suffix,key_ciphertext,status,priority,fail_count,last_error,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,0,'',?,?)`,
		uk.ID, uk.Provider, uk.Name, uk.KeyPrefix, uk.KeySuffix, uk.KeyCiphertext, uk.Status, uk.Priority,
		formatTime(ts), formatTime(ts))
	if err != nil {
		return UpstreamKey{}, err
	}
	return uk, nil
}

func (s *Store) ListUpstreamKeys(ctx context.Context, provider string) ([]UpstreamKey, error) {
	q := `SELECT id,provider,name,key_prefix,key_suffix,key_ciphertext,status,priority,fail_count,last_error,last_used_at,created_at,updated_at FROM upstream_keys`
	args := []any{}
	if provider != "" {
		q += ` WHERE provider=?`
		args = append(args, provider)
	}
	q += ` ORDER BY provider, priority ASC, created_at DESC`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UpstreamKey
	for rows.Next() {
		uk, err := scanUpstreamKey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, uk)
	}
	return out, rows.Err()
}

func (s *Store) UpdateUpstreamKeyStatus(ctx context.Context, id, status string) error {
	switch status {
	case "active", "disabled", "unhealthy":
	default:
		return fmt.Errorf("%w: status", ErrInvalidInput)
	}
	res, err := s.db.ExecContext(ctx, `UPDATE upstream_keys SET status=?, updated_at=? WHERE id=?`, status, formatTime(nowUTC()), id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteUpstreamKey(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM upstream_keys WHERE id=?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// PickUpstreamKeys returns active keys for provider ordered by priority then least recently used.
func (s *Store) PickUpstreamKeys(ctx context.Context, provider string) ([]UpstreamKey, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,provider,name,key_prefix,key_suffix,key_ciphertext,status,priority,fail_count,last_error,last_used_at,created_at,updated_at
		FROM upstream_keys WHERE provider=? AND status='active' ORDER BY priority ASC, COALESCE(last_used_at,'') ASC, created_at ASC`, provider)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UpstreamKey
	for rows.Next() {
		uk, err := scanUpstreamKey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, uk)
	}
	if len(out) == 0 {
		return nil, ErrNoUpstream
	}
	return out, rows.Err()
}

func (s *Store) DecryptUpstreamKey(uk UpstreamKey) (string, error) {
	return crypto.Decrypt(s.secret, uk.KeyCiphertext)
}

func (s *Store) MarkUpstreamUsed(ctx context.Context, id string) {
	_, _ = s.db.ExecContext(ctx, `UPDATE upstream_keys SET last_used_at=?, fail_count=0, last_error='', status=CASE WHEN status='unhealthy' THEN 'active' ELSE status END, updated_at=? WHERE id=?`,
		formatTime(nowUTC()), formatTime(nowUTC()), id)
}

func (s *Store) MarkUpstreamFail(ctx context.Context, id, errMsg string) {
	_, _ = s.db.ExecContext(ctx, `UPDATE upstream_keys SET fail_count=fail_count+1, last_error=?, updated_at=?,
		status=CASE WHEN fail_count+1 >= 5 THEN 'unhealthy' ELSE status END WHERE id=?`,
		trimErr(errMsg), formatTime(nowUTC()), id)
}

func trimErr(s string) string {
	if len(s) > 500 {
		return s[:500]
	}
	return s
}

type scannable interface {
	Scan(dest ...any) error
}

func scanVirtualKey(row scannable) (VirtualKey, error) {
	var vk VirtualKey
	var lastUsed, revoked sql.NullString
	var cAt string
	if err := row.Scan(&vk.ID, &vk.AppID, &vk.Name, &vk.KeyPrefix, &vk.KeyHash, &vk.Status, &lastUsed, &cAt, &revoked); err != nil {
		return VirtualKey{}, err
	}
	vk.CreatedAt = parseTime(cAt)
	vk.LastUsedAt = nullTime(lastUsed)
	vk.RevokedAt = nullTime(revoked)
	return vk, nil
}

func scanUpstreamKey(row scannable) (UpstreamKey, error) {
	var uk UpstreamKey
	var lastUsed sql.NullString
	var cAt, uAt string
	if err := row.Scan(&uk.ID, &uk.Provider, &uk.Name, &uk.KeyPrefix, &uk.KeySuffix, &uk.KeyCiphertext, &uk.Status, &uk.Priority, &uk.FailCount, &uk.LastError, &lastUsed, &cAt, &uAt); err != nil {
		return UpstreamKey{}, err
	}
	uk.LastUsedAt = nullTime(lastUsed)
	uk.CreatedAt = parseTime(cAt)
	uk.UpdatedAt = parseTime(uAt)
	uk.MaskedKey = crypto.MaskKey(uk.KeyPrefix, uk.KeySuffix)
	return uk, nil
}
