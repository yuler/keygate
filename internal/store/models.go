package store

import "time"

type App struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Description   string    `json:"description"`
	Provider      string    `json:"provider"`
	Status        string    `json:"status"`
	CircuitReason string    `json:"circuit_reason,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type Quota struct {
	AppID                string    `json:"app_id"`
	DailyTokenLimit      int64     `json:"daily_token_limit"`
	MonthlyTokenLimit    int64     `json:"monthly_token_limit"`
	DailyCostLimitUSD    float64   `json:"daily_cost_limit_usd"`
	MonthlyCostLimitUSD  float64   `json:"monthly_cost_limit_usd"`
	DailyRequestLimit    int64     `json:"daily_request_limit"`
	MonthlyRequestLimit  int64     `json:"monthly_request_limit"`
	UpdatedAt            time.Time `json:"updated_at"`
}

type VirtualKey struct {
	ID         string     `json:"id"`
	AppID      string     `json:"app_id"`
	Name       string     `json:"name"`
	KeyPrefix  string     `json:"key_prefix"`
	KeyHash    string     `json:"-"`
	Status     string     `json:"status"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	// RawKey is only set on create response once.
	RawKey string `json:"key,omitempty"`
}

type UpstreamKey struct {
	ID            string     `json:"id"`
	Provider      string     `json:"provider"`
	Name          string     `json:"name"`
	KeyPrefix     string     `json:"key_prefix"`
	KeySuffix     string     `json:"key_suffix"`
	KeyCiphertext string     `json:"-"`
	Status        string     `json:"status"`
	Priority      int        `json:"priority"`
	FailCount     int        `json:"fail_count"`
	LastError     string     `json:"last_error,omitempty"`
	LastUsedAt    *time.Time `json:"last_used_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	MaskedKey     string     `json:"masked_key"`
}

type RequestLog struct {
	ID               string    `json:"id"`
	AppID            string    `json:"app_id"`
	VirtualKeyID     string    `json:"virtual_key_id"`
	UpstreamKeyID    string    `json:"upstream_key_id"`
	Provider         string    `json:"provider"`
	Model            string    `json:"model"`
	Method           string    `json:"method"`
	Path             string    `json:"path"`
	StatusCode       int       `json:"status_code"`
	Stream           bool      `json:"stream"`
	PromptTokens     int64     `json:"prompt_tokens"`
	CompletionTokens int64     `json:"completion_tokens"`
	TotalTokens      int64     `json:"total_tokens"`
	CostUSD          float64   `json:"cost_usd"`
	LatencyMS        int64     `json:"latency_ms"`
	Error            string    `json:"error,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
}

type UsageBucket struct {
	AppID            string  `json:"app_id"`
	Period           string  `json:"period"`
	RequestCount     int64   `json:"request_count"`
	SuccessCount     int64   `json:"success_count"`
	FailureCount     int64   `json:"failure_count"`
	PromptTokens     int64   `json:"prompt_tokens"`
	CompletionTokens int64   `json:"completion_tokens"`
	TotalTokens      int64   `json:"total_tokens"`
	CostUSD          float64 `json:"cost_usd"`
}

type DashboardOverview struct {
	Apps            int     `json:"apps"`
	ActiveApps      int     `json:"active_apps"`
	CircuitOpenApps int     `json:"circuit_open_apps"`
	VirtualKeys     int     `json:"virtual_keys"`
	UpstreamKeys    int     `json:"upstream_keys"`
	RequestsToday   int64   `json:"requests_today"`
	TokensToday     int64   `json:"tokens_today"`
	CostTodayUSD    float64 `json:"cost_today_usd"`
	FailureRateToday float64 `json:"failure_rate_today"`
}

type AuthContext struct {
	VirtualKey VirtualKey
	App        App
	Quota      Quota
}
