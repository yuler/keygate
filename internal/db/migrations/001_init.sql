-- +goose Up
CREATE TABLE IF NOT EXISTS apps (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    provider TEXT NOT NULL CHECK (provider IN ('deepseek', 'ark', 'dashscope')),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled', 'circuit_open')),
    circuit_reason TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS app_quotas (
    app_id TEXT PRIMARY KEY REFERENCES apps(id) ON DELETE CASCADE,
    daily_token_limit INTEGER NOT NULL DEFAULT 0,      -- 0 = unlimited
    monthly_token_limit INTEGER NOT NULL DEFAULT 0,
    daily_cost_limit_usd REAL NOT NULL DEFAULT 0,
    monthly_cost_limit_usd REAL NOT NULL DEFAULT 0,
    daily_request_limit INTEGER NOT NULL DEFAULT 0,
    monthly_request_limit INTEGER NOT NULL DEFAULT 0,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS virtual_keys (
    id TEXT PRIMARY KEY,
    app_id TEXT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    key_prefix TEXT NOT NULL,
    key_hash TEXT NOT NULL UNIQUE,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'revoked')),
    last_used_at TEXT,
    created_at TEXT NOT NULL,
    revoked_at TEXT
);

CREATE INDEX IF NOT EXISTS idx_virtual_keys_app ON virtual_keys(app_id);
CREATE INDEX IF NOT EXISTS idx_virtual_keys_hash ON virtual_keys(key_hash);

CREATE TABLE IF NOT EXISTS upstream_keys (
    id TEXT PRIMARY KEY,
    provider TEXT NOT NULL CHECK (provider IN ('deepseek', 'ark', 'dashscope')),
    name TEXT NOT NULL,
    key_prefix TEXT NOT NULL,
    key_suffix TEXT NOT NULL,
    key_ciphertext TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled', 'unhealthy')),
    priority INTEGER NOT NULL DEFAULT 100,
    fail_count INTEGER NOT NULL DEFAULT 0,
    last_error TEXT NOT NULL DEFAULT '',
    last_used_at TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_upstream_keys_provider ON upstream_keys(provider, status, priority);

CREATE TABLE IF NOT EXISTS request_logs (
    id TEXT PRIMARY KEY,
    app_id TEXT NOT NULL,
    virtual_key_id TEXT NOT NULL,
    upstream_key_id TEXT NOT NULL DEFAULT '',
    provider TEXT NOT NULL,
    model TEXT NOT NULL DEFAULT '',
    method TEXT NOT NULL,
    path TEXT NOT NULL,
    status_code INTEGER NOT NULL DEFAULT 0,
    stream INTEGER NOT NULL DEFAULT 0,
    prompt_tokens INTEGER NOT NULL DEFAULT 0,
    completion_tokens INTEGER NOT NULL DEFAULT 0,
    total_tokens INTEGER NOT NULL DEFAULT 0,
    cost_usd REAL NOT NULL DEFAULT 0,
    latency_ms INTEGER NOT NULL DEFAULT 0,
    error TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_request_logs_app_created ON request_logs(app_id, created_at);
CREATE INDEX IF NOT EXISTS idx_request_logs_created ON request_logs(created_at);

CREATE TABLE IF NOT EXISTS usage_daily (
    app_id TEXT NOT NULL,
    day TEXT NOT NULL, -- YYYY-MM-DD UTC
    request_count INTEGER NOT NULL DEFAULT 0,
    success_count INTEGER NOT NULL DEFAULT 0,
    failure_count INTEGER NOT NULL DEFAULT 0,
    prompt_tokens INTEGER NOT NULL DEFAULT 0,
    completion_tokens INTEGER NOT NULL DEFAULT 0,
    total_tokens INTEGER NOT NULL DEFAULT 0,
    cost_usd REAL NOT NULL DEFAULT 0,
    PRIMARY KEY (app_id, day)
);

CREATE TABLE IF NOT EXISTS usage_monthly (
    app_id TEXT NOT NULL,
    month TEXT NOT NULL, -- YYYY-MM UTC
    request_count INTEGER NOT NULL DEFAULT 0,
    success_count INTEGER NOT NULL DEFAULT 0,
    failure_count INTEGER NOT NULL DEFAULT 0,
    prompt_tokens INTEGER NOT NULL DEFAULT 0,
    completion_tokens INTEGER NOT NULL DEFAULT 0,
    total_tokens INTEGER NOT NULL DEFAULT 0,
    cost_usd REAL NOT NULL DEFAULT 0,
    PRIMARY KEY (app_id, month)
);

-- +goose Down
DROP TABLE IF EXISTS usage_monthly;
DROP TABLE IF EXISTS usage_daily;
DROP TABLE IF EXISTS request_logs;
DROP TABLE IF EXISTS upstream_keys;
DROP TABLE IF EXISTS virtual_keys;
DROP TABLE IF EXISTS app_quotas;
DROP TABLE IF EXISTS apps;
