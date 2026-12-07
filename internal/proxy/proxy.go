package proxy

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/yuler/keygate/internal/providers"
	"github.com/yuler/keygate/internal/quota"
	"github.com/yuler/keygate/internal/store"
	"github.com/yuler/keygate/internal/usage"
)

type Handler struct {
	Store   *store.Store
	Quota   *quota.Checker
	Pricer  usage.Pricer
	Client  *http.Client
}

func New(st *store.Store, q *quota.Checker, pricer usage.Pricer) *Handler {
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   20,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ResponseHeaderTimeout: 0, // allow long SSE
	}
	return &Handler{
		Store:  st,
		Quota:  q,
		Pricer: pricer,
		Client: &http.Client{Transport: transport, Timeout: 0},
	}
}

type bodyMeta struct {
	Model  string `json:"model"`
	Stream bool   `json:"stream"`
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	authHeader := r.Header.Get("Authorization")
	rawKey := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer"))
	rawKey = strings.TrimSpace(rawKey)
	if rawKey == "" {
		rawKey = strings.TrimSpace(r.Header.Get("X-API-Key"))
	}
	auth, err := h.Store.AuthenticateVirtualKey(r.Context(), rawKey)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "invalid_api_key", "Invalid virtual API key")
		return
	}

	decision, err := h.Quota.Check(r.Context(), auth.App, auth.Quota)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "quota_check_failed", err.Error())
		return
	}
	if !decision.OK {
		writeErr(w, http.StatusTooManyRequests, "quota_exceeded", decision.Reason)
		h.Store.RecordUsageAsync(store.UsageRecord{
			AppID: auth.App.ID, VirtualKeyID: auth.VirtualKey.ID, Provider: auth.App.Provider,
			Method: r.Method, Path: r.URL.Path, StatusCode: http.StatusTooManyRequests,
			Error: decision.Reason, At: time.Now().UTC(), LatencyMS: time.Since(start).Milliseconds(),
		})
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 32<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "failed to read body")
		return
	}
	_ = r.Body.Close()

	var meta bodyMeta
	if len(body) > 0 && (r.Method == http.MethodPost || r.Method == http.MethodPut) {
		_ = json.Unmarshal(body, &meta)
	}
	stream := meta.Stream || strings.Contains(r.Header.Get("Accept"), "text/event-stream")

	keys, err := h.Store.PickUpstreamKeys(r.Context(), auth.App.Provider)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "no_upstream", "No healthy upstream key configured for provider")
		h.Store.RecordUsageAsync(store.UsageRecord{
			AppID: auth.App.ID, VirtualKeyID: auth.VirtualKey.ID, Provider: auth.App.Provider,
			Model: meta.Model, Method: r.Method, Path: r.URL.Path, StatusCode: http.StatusBadGateway,
			Stream: stream, Error: err.Error(), At: time.Now().UTC(), LatencyMS: time.Since(start).Milliseconds(),
		})
		return
	}

	baseURL, err := providers.BaseURL(auth.App.Provider)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "provider_error", err.Error())
		return
	}

	path := r.URL.Path
	// Accept both /v1/... and /proxy/v1/...
	path = strings.TrimPrefix(path, "/proxy")
	if !strings.HasPrefix(path, "/v1") && !strings.HasPrefix(path, "/chat") && !strings.HasPrefix(path, "/models") {
		// keep as-is; OpenAI-compat providers expect /v1/... or /chat/completions under their base
	}
	targetPath := path
	if strings.HasPrefix(baseURL, "https://api.deepseek.com") && strings.HasPrefix(path, "/v1") {
		// DeepSeek accepts /v1/... on base https://api.deepseek.com
		targetPath = path
	}

	var lastErr error
	for _, uk := range keys {
		apiKey, err := h.Store.DecryptUpstreamKey(uk)
		if err != nil {
			lastErr = err
			continue
		}
		upstreamURL := strings.TrimRight(baseURL, "/") + targetPath
		if r.URL.RawQuery != "" {
			upstreamURL += "?" + r.URL.RawQuery
		}

		req, err := http.NewRequestWithContext(r.Context(), r.Method, upstreamURL, bytes.NewReader(body))
		if err != nil {
			lastErr = err
			continue
		}
		copyHopHeaders(r.Header, req.Header)
		req.Header.Set("Authorization", "Bearer "+apiKey)
		req.Header.Del("X-API-Key")
		if req.Header.Get("Content-Type") == "" && len(body) > 0 {
			req.Header.Set("Content-Type", "application/json")
		}

		resp, err := h.Client.Do(req)
		if err != nil {
			lastErr = err
			h.Store.MarkUpstreamFail(r.Context(), uk.ID, err.Error())
			continue
		}

		// Failover on 401/403/429/5xx for non-stream first byte decisions; for stream we commit.
		if shouldFailover(resp.StatusCode) && !stream {
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
			_ = resp.Body.Close()
			lastErr = fmt.Errorf("upstream status %d: %s", resp.StatusCode, truncate(string(b), 200))
			h.Store.MarkUpstreamFail(r.Context(), uk.ID, lastErr.Error())
			continue
		}

		h.Store.MarkUpstreamUsed(r.Context(), uk.ID)
		h.writeUpstream(w, r, resp, auth, uk, meta, stream, body, start)
		return
	}

	msg := "all upstream keys failed"
	if lastErr != nil {
		msg = lastErr.Error()
	}
	writeErr(w, http.StatusBadGateway, "upstream_failed", msg)
	h.Store.RecordUsageAsync(store.UsageRecord{
		AppID: auth.App.ID, VirtualKeyID: auth.VirtualKey.ID, Provider: auth.App.Provider,
		Model: meta.Model, Method: r.Method, Path: r.URL.Path, StatusCode: http.StatusBadGateway,
		Stream: stream, Error: msg, At: time.Now().UTC(), LatencyMS: time.Since(start).Milliseconds(),
	})
}

func (h *Handler) writeUpstream(w http.ResponseWriter, r *http.Request, resp *http.Response, auth store.AuthContext, uk store.UpstreamKey, meta bodyMeta, stream bool, reqBody []byte, start time.Time) {
	defer resp.Body.Close()
	for k, vv := range resp.Header {
		if isHopHeader(k) {
			continue
		}
		for _, v := range vv {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)

	var promptTokens, completionTokens, totalTokens int64
	var errMsg string
	recStream := stream

	if stream || strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		recStream = true
		flusher, _ := w.(http.Flusher)
		reader := bufio.NewReader(resp.Body)
		var usageFromSSE *usageBlob
		for {
			line, err := reader.ReadBytes('\n')
			if len(line) > 0 {
				_, _ = w.Write(line)
				if flusher != nil {
					flusher.Flush()
				}
				if u := parseSSEUsage(line); u != nil {
					usageFromSSE = u
				}
			}
			if err != nil {
				if !errors.Is(err, io.EOF) && r.Context().Err() == nil {
					errMsg = err.Error()
				}
				break
			}
		}
		if usageFromSSE != nil {
			promptTokens = usageFromSSE.PromptTokens
			completionTokens = usageFromSSE.CompletionTokens
			totalTokens = usageFromSSE.TotalTokens
		}
	} else {
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			errMsg = err.Error()
		} else {
			_, _ = w.Write(body)
			if u := parseJSONUsage(body); u != nil {
				promptTokens = u.PromptTokens
				completionTokens = u.CompletionTokens
				totalTokens = u.TotalTokens
			}
			if resp.StatusCode >= 400 {
				errMsg = truncate(string(body), 300)
			}
		}
	}

	if totalTokens == 0 {
		totalTokens = promptTokens + completionTokens
	}
	cost := h.Pricer.Estimate(meta.Model, promptTokens, completionTokens)
	h.Store.RecordUsageAsync(store.UsageRecord{
		AppID: auth.App.ID, VirtualKeyID: auth.VirtualKey.ID, UpstreamKeyID: uk.ID,
		Provider: auth.App.Provider, Model: meta.Model, Method: r.Method, Path: r.URL.Path,
		StatusCode: resp.StatusCode, Stream: recStream,
		PromptTokens: promptTokens, CompletionTokens: completionTokens, TotalTokens: totalTokens,
		CostUSD: cost, LatencyMS: time.Since(start).Milliseconds(), Error: errMsg, At: time.Now().UTC(),
	})
	go h.Quota.ReevaluateAfterUsage(context.Background(), auth.App.ID)
	_ = reqBody
}

type usageBlob struct {
	PromptTokens     int64 `json:"prompt_tokens"`
	CompletionTokens int64 `json:"completion_tokens"`
	TotalTokens      int64 `json:"total_tokens"`
}

func parseJSONUsage(body []byte) *usageBlob {
	var envelope struct {
		Usage *usageBlob `json:"usage"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil
	}
	return envelope.Usage
}

func parseSSEUsage(line []byte) *usageBlob {
	s := strings.TrimSpace(string(line))
	if !strings.HasPrefix(s, "data:") {
		return nil
	}
	payload := strings.TrimSpace(strings.TrimPrefix(s, "data:"))
	if payload == "" || payload == "[DONE]" {
		return nil
	}
	var envelope struct {
		Usage *usageBlob `json:"usage"`
	}
	if err := json.Unmarshal([]byte(payload), &envelope); err != nil {
		return nil
	}
	return envelope.Usage
}

func shouldFailover(code int) bool {
	return code == 401 || code == 403 || code == 429 || code >= 500
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]any{
			"message": msg,
			"type":    code,
			"code":    code,
		},
	})
}

func copyHopHeaders(src, dst http.Header) {
	for k, vv := range src {
		if isHopHeader(k) || strings.EqualFold(k, "Authorization") || strings.EqualFold(k, "Host") || strings.EqualFold(k, "Content-Length") {
			continue
		}
		for _, v := range vv {
			dst.Add(k, v)
		}
	}
}

func isHopHeader(k string) bool {
	switch strings.ToLower(k) {
	case "connection", "keep-alive", "proxy-authenticate", "proxy-authorization", "te", "trailers", "transfer-encoding", "upgrade":
		return true
	default:
		return false
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
