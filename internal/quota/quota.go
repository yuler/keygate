package quota

import (
	"context"
	"fmt"
	"time"

	"github.com/yuler/keygate/internal/store"
)

type Checker struct {
	Store *store.Store
}

type Decision struct {
	OK     bool
	Reason string
}

func (c *Checker) Check(ctx context.Context, app store.App, q store.Quota) (Decision, error) {
	if app.Status == "circuit_open" {
		return Decision{OK: false, Reason: firstNonEmpty(app.CircuitReason, "circuit open")}, nil
	}
	if app.Status == "disabled" {
		return Decision{OK: false, Reason: "app disabled"}, nil
	}

	now := time.Now().UTC()
	day, err := c.Store.GetUsageDaily(ctx, app.ID, now.Format("2006-01-02"))
	if err != nil {
		return Decision{}, err
	}
	month, err := c.Store.GetUsageMonthly(ctx, app.ID, now.Format("2006-01"))
	if err != nil {
		return Decision{}, err
	}

	if reason := exceeded(q, day, month); reason != "" {
		_ = c.Store.SetCircuit(ctx, app.ID, "circuit_open", reason)
		return Decision{OK: false, Reason: reason}, nil
	}
	return Decision{OK: true}, nil
}

// ReevaluateAfterUsage opens/closes circuit based on latest counters.
func (c *Checker) ReevaluateAfterUsage(ctx context.Context, appID string) {
	app, err := c.Store.GetApp(ctx, appID)
	if err != nil {
		return
	}
	q, err := c.Store.GetQuota(ctx, appID)
	if err != nil {
		return
	}
	now := time.Now().UTC()
	day, _ := c.Store.GetUsageDaily(ctx, appID, now.Format("2006-01-02"))
	month, _ := c.Store.GetUsageMonthly(ctx, appID, now.Format("2006-01"))
	if reason := exceeded(q, day, month); reason != "" {
		_ = c.Store.SetCircuit(ctx, appID, "circuit_open", reason)
		return
	}
	if app.Status == "circuit_open" {
		_ = c.Store.SetCircuit(ctx, appID, "active", "")
	}
}

func exceeded(q store.Quota, day, month store.UsageBucket) string {
	if q.DailyRequestLimit > 0 && day.RequestCount >= q.DailyRequestLimit {
		return fmt.Sprintf("daily request limit exceeded (%d/%d)", day.RequestCount, q.DailyRequestLimit)
	}
	if q.MonthlyRequestLimit > 0 && month.RequestCount >= q.MonthlyRequestLimit {
		return fmt.Sprintf("monthly request limit exceeded (%d/%d)", month.RequestCount, q.MonthlyRequestLimit)
	}
	if q.DailyTokenLimit > 0 && day.TotalTokens >= q.DailyTokenLimit {
		return fmt.Sprintf("daily token limit exceeded (%d/%d)", day.TotalTokens, q.DailyTokenLimit)
	}
	if q.MonthlyTokenLimit > 0 && month.TotalTokens >= q.MonthlyTokenLimit {
		return fmt.Sprintf("monthly token limit exceeded (%d/%d)", month.TotalTokens, q.MonthlyTokenLimit)
	}
	if q.DailyCostLimitUSD > 0 && day.CostUSD >= q.DailyCostLimitUSD {
		return fmt.Sprintf("daily cost limit exceeded (%.4f/%.4f USD)", day.CostUSD, q.DailyCostLimitUSD)
	}
	if q.MonthlyCostLimitUSD > 0 && month.CostUSD >= q.MonthlyCostLimitUSD {
		return fmt.Sprintf("monthly cost limit exceeded (%.4f/%.4f USD)", month.CostUSD, q.MonthlyCostLimitUSD)
	}
	return ""
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
