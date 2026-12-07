package proxy_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yuler/keygate/internal/db"
	"github.com/yuler/keygate/internal/proxy"
	"github.com/yuler/keygate/internal/quota"
	"github.com/yuler/keygate/internal/store"
	"github.com/yuler/keygate/internal/usage"
)

func TestProxyNonStreamAndFailover(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.db")
	sqlDB, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	st := store.New(sqlDB, "secret-key-for-tests-32b!!!!")
	ctx := context.Background()

	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		auth := r.Header.Get("Authorization")
		if strings.Contains(auth, "bad-key") {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "chatcmpl-1",
			"choices": []any{
				map[string]any{"message": map[string]any{"role": "assistant", "content": "hi"}},
			},
			"usage": map[string]any{"prompt_tokens": 3, "completion_tokens": 2, "total_tokens": 5},
		})
	}))
	defer upstream.Close()

	app, _, err := st.CreateApp(ctx, store.CreateAppInput{Name: "app", Provider: "deepseek"})
	if err != nil {
		t.Fatal(err)
	}
	vk, err := st.CreateVirtualKey(ctx, app.ID, "k")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = st.CreateUpstreamKey(ctx, store.CreateUpstreamKeyInput{Provider: "deepseek", Name: "bad", APIKey: "bad-key", Priority: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err = st.CreateUpstreamKey(ctx, store.CreateUpstreamKeyInput{Provider: "deepseek", Name: "good", APIKey: "good-key", Priority: 2}); err != nil {
		t.Fatal(err)
	}

	h := proxy.New(st, &quota.Checker{Store: st}, usage.Pricer{PromptPerM: 1, CompletionPerM: 2})
	h.Client = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		req.URL.Scheme = "http"
		req.URL.Host = strings.TrimPrefix(upstream.URL, "http://")
		return http.DefaultTransport.RoundTrip(req)
	})}

	body := `{"model":"deepseek-chat","messages":[{"role":"user","content":"hi"}]}`
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+vk.RawKey)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != 200 {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	if calls < 2 {
		t.Fatalf("expected failover call count >=2, got %d", calls)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		day, _ := st.GetUsageDaily(ctx, app.ID, time.Now().UTC().Format("2006-01-02"))
		if day.RequestCount >= 1 && day.TotalTokens >= 5 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("usage not recorded")
}

func TestProxySSE(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sse.db")
	sqlDB, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	st := store.New(sqlDB, "secret-key-for-tests-32b!!!!")
	ctx := context.Background()
	app, _, err := st.CreateApp(ctx, store.CreateAppInput{Name: "sse", Provider: "deepseek"})
	if err != nil {
		t.Fatal(err)
	}
	vk, err := st.CreateVirtualKey(ctx, app.ID, "k")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = st.CreateUpstreamKey(ctx, store.CreateUpstreamKeyInput{Provider: "deepseek", Name: "g", APIKey: "good", Priority: 1}); err != nil {
		t.Fatal(err)
	}

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"a\"}}]}\n\n")
		fl.Flush()
		_, _ = io.WriteString(w, "data: {\"usage\":{\"prompt_tokens\":1,\"completion_tokens\":1,\"total_tokens\":2}}\n\n")
		fl.Flush()
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()

	h := proxy.New(st, &quota.Checker{Store: st}, usage.Pricer{})
	h.Client = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		req.URL.Scheme = "http"
		req.URL.Host = strings.TrimPrefix(upstream.URL, "http://")
		return http.DefaultTransport.RoundTrip(req)
	})}

	body := `{"model":"deepseek-chat","stream":true,"messages":[{"role":"user","content":"hi"}]}`
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+vk.RawKey)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != 200 {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "[DONE]") {
		t.Fatalf("missing SSE body: %s", rr.Body.String())
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
