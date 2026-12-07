package store_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/yuler/keygate/internal/db"
	"github.com/yuler/keygate/internal/store"
)

func testStore(t *testing.T) *store.Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	sqlDB, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	return store.New(sqlDB, "test-secret-key-32-bytes-long!!")
}

func TestVirtualKeyAuthAndRevoke(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	app, _, err := st.CreateApp(ctx, store.CreateAppInput{Name: "webot", Provider: "deepseek"})
	if err != nil {
		t.Fatal(err)
	}
	vk, err := st.CreateVirtualKey(ctx, app.ID, "main")
	if err != nil {
		t.Fatal(err)
	}
	if vk.RawKey == "" || vk.KeyPrefix == "" {
		t.Fatalf("expected raw key once: %+v", vk)
	}
	auth, err := st.AuthenticateVirtualKey(ctx, vk.RawKey)
	if err != nil {
		t.Fatal(err)
	}
	if auth.App.ID != app.ID {
		t.Fatalf("app mismatch")
	}
	if err := st.RevokeVirtualKey(ctx, vk.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AuthenticateVirtualKey(ctx, vk.RawKey); err != store.ErrUnauthorized {
		t.Fatalf("expected unauthorized, got %v", err)
	}
}

func TestUpstreamFailoverOrder(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	a, err := st.CreateUpstreamKey(ctx, store.CreateUpstreamKeyInput{Provider: "ark", Name: "a", APIKey: "sk-aaa-1111", Priority: 10})
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.CreateUpstreamKey(ctx, store.CreateUpstreamKeyInput{Provider: "ark", Name: "b", APIKey: "sk-bbb-2222", Priority: 20})
	if err != nil {
		t.Fatal(err)
	}
	keys, err := st.PickUpstreamKeys(ctx, "ark")
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 2 || keys[0].ID != a.ID || keys[1].ID != b.ID {
		t.Fatalf("unexpected order: %+v", keys)
	}
	for i := 0; i < 5; i++ {
		st.MarkUpstreamFail(ctx, a.ID, "boom")
	}
	keys, err = st.PickUpstreamKeys(ctx, "ark")
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 1 || keys[0].ID != b.ID {
		t.Fatalf("expected only healthy key b, got %+v", keys)
	}
}

func TestUsageAccounting(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	app, _, err := st.CreateApp(ctx, store.CreateAppInput{Name: "k41", Provider: "dashscope"})
	if err != nil {
		t.Fatal(err)
	}
	err = st.RecordUsage(ctx, store.UsageRecord{
		AppID: app.ID, VirtualKeyID: "vk", Provider: "dashscope", Method: "POST", Path: "/v1/chat/completions",
		StatusCode: 200, PromptTokens: 10, CompletionTokens: 20, TotalTokens: 30, CostUSD: 0.01,
	})
	if err != nil {
		t.Fatal(err)
	}
	day, err := st.GetUsageDaily(ctx, app.ID, time.Now().UTC().Format("2006-01-02"))
	if err != nil {
		t.Fatal(err)
	}
	if day.RequestCount != 1 || day.TotalTokens != 30 {
		t.Fatalf("unexpected daily: %+v", day)
	}
}
