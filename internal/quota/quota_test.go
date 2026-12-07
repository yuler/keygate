package quota_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/yuler/keygate/internal/db"
	"github.com/yuler/keygate/internal/quota"
	"github.com/yuler/keygate/internal/store"
)

func TestCircuitBreakOnDailyRequests(t *testing.T) {
	path := filepath.Join(t.TempDir(), "q.db")
	sqlDB, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	st := store.New(sqlDB, "secret")
	ctx := context.Background()
	app, q, err := st.CreateApp(ctx, store.CreateAppInput{
		Name: "limited", Provider: "deepseek",
		Quota: store.Quota{DailyRequestLimit: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = q
	checker := &quota.Checker{Store: st}
	d1, err := checker.Check(ctx, app, store.Quota{DailyRequestLimit: 1})
	if err != nil || !d1.OK {
		t.Fatalf("first check should pass: %+v %v", d1, err)
	}
	if err := st.RecordUsage(ctx, store.UsageRecord{AppID: app.ID, StatusCode: 200, Method: "POST", Path: "/v1/x", Provider: "deepseek"}); err != nil {
		t.Fatal(err)
	}
	app2, _ := st.GetApp(ctx, app.ID)
	q2, _ := st.GetQuota(ctx, app.ID)
	d2, err := checker.Check(ctx, app2, q2)
	if err != nil {
		t.Fatal(err)
	}
	if d2.OK {
		t.Fatalf("expected circuit/quota fail, got %+v", d2)
	}
	app3, _ := st.GetApp(ctx, app.ID)
	if app3.Status != "circuit_open" {
		t.Fatalf("expected circuit_open, got %s (%s)", app3.Status, app3.CircuitReason)
	}
}
