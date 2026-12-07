package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/yuler/keygate/internal/providers"
	"github.com/yuler/keygate/internal/store"
)

type AdminAPI struct {
	Store      *store.Store
	AdminToken string
}

func (a *AdminAPI) Routes() chi.Router {
	r := chi.NewRouter()
	r.Use(a.adminAuth)
	r.Get("/overview", a.overview)
	r.Get("/providers", a.listProviders)

	r.Get("/apps", a.listApps)
	r.Post("/apps", a.createApp)
	r.Get("/apps/{id}", a.getApp)
	r.Patch("/apps/{id}", a.updateApp)
	r.Delete("/apps/{id}", a.deleteApp)
	r.Get("/apps/{id}/quota", a.getQuota)
	r.Put("/apps/{id}/quota", a.putQuota)
	r.Post("/apps/{id}/circuit/reset", a.resetCircuit)

	r.Get("/virtual-keys", a.listVirtualKeys)
	r.Post("/apps/{id}/virtual-keys", a.createVirtualKey)
	r.Post("/virtual-keys/{id}/revoke", a.revokeVirtualKey)

	r.Get("/upstream-keys", a.listUpstreamKeys)
	r.Post("/upstream-keys", a.createUpstreamKey)
	r.Patch("/upstream-keys/{id}", a.patchUpstreamKey)
	r.Delete("/upstream-keys/{id}", a.deleteUpstreamKey)

	r.Get("/usage/daily", a.usageDaily)
	r.Get("/usage/requests", a.usageRequests)
	return r
}

func (a *AdminAPI) adminAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.AdminToken == "" {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "KEYGATE_ADMIN_TOKEN is not configured"})
			return
		}
		token := bearer(r)
		if token == "" {
			token = strings.TrimSpace(r.Header.Get("X-Admin-Token"))
		}
		if token != a.AdminToken {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *AdminAPI) overview(w http.ResponseWriter, r *http.Request) {
	o, err := a.Store.Overview(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func (a *AdminAPI) listProviders(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, providers.All)
}

func (a *AdminAPI) listApps(w http.ResponseWriter, r *http.Request) {
	apps, err := a.Store.ListApps(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	type row struct {
		store.App
		Quota store.Quota       `json:"quota"`
		Today store.UsageBucket `json:"usage_today"`
		Month store.UsageBucket `json:"usage_month"`
	}
	now := time.Now().UTC()
	out := make([]row, 0, len(apps))
	for _, app := range apps {
		q, _ := a.Store.GetQuota(r.Context(), app.ID)
		day, _ := a.Store.GetUsageDaily(r.Context(), app.ID, now.Format("2006-01-02"))
		month, _ := a.Store.GetUsageMonthly(r.Context(), app.ID, now.Format("2006-01"))
		out = append(out, row{App: app, Quota: q, Today: day, Month: month})
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *AdminAPI) createApp(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name        string      `json:"name"`
		Description string      `json:"description"`
		Provider    string      `json:"provider"`
		Quota       store.Quota `json:"quota"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid json"})
		return
	}
	app, q, err := a.Store.CreateApp(r.Context(), store.CreateAppInput{
		Name: body.Name, Description: body.Description, Provider: body.Provider, Quota: body.Quota,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"app": app, "quota": q})
}

func (a *AdminAPI) getApp(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	app, err := a.Store.GetApp(r.Context(), id)
	if err != nil {
		writeErr(w, err)
		return
	}
	q, _ := a.Store.GetQuota(r.Context(), id)
	now := time.Now().UTC()
	day, _ := a.Store.GetUsageDaily(r.Context(), id, now.Format("2006-01-02"))
	month, _ := a.Store.GetUsageMonthly(r.Context(), id, now.Format("2006-01"))
	writeJSON(w, http.StatusOK, map[string]any{"app": app, "quota": q, "usage_today": day, "usage_month": month})
}

func (a *AdminAPI) updateApp(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var body struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
		Provider    *string `json:"provider"`
		Status      *string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid json"})
		return
	}
	app, err := a.Store.UpdateApp(r.Context(), id, store.UpdateAppInput{
		Name: body.Name, Description: body.Description, Provider: body.Provider, Status: body.Status,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, app)
}

func (a *AdminAPI) deleteApp(w http.ResponseWriter, r *http.Request) {
	if err := a.Store.DeleteApp(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *AdminAPI) getQuota(w http.ResponseWriter, r *http.Request) {
	q, err := a.Store.GetQuota(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, q)
}

func (a *AdminAPI) putQuota(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var q store.Quota
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid json"})
		return
	}
	q.AppID = id
	out, err := a.Store.UpsertQuota(r.Context(), q)
	if err != nil {
		writeErr(w, err)
		return
	}
	// Clear circuit if quotas raised and no longer exceeded — leave to next request reevaluate.
	writeJSON(w, http.StatusOK, out)
}

func (a *AdminAPI) resetCircuit(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if _, err := a.Store.GetApp(r.Context(), id); err != nil {
		writeErr(w, err)
		return
	}
	if err := a.Store.SetCircuit(r.Context(), id, "active", ""); err != nil {
		writeErr(w, err)
		return
	}
	app, _ := a.Store.GetApp(r.Context(), id)
	writeJSON(w, http.StatusOK, app)
}

func (a *AdminAPI) listVirtualKeys(w http.ResponseWriter, r *http.Request) {
	keys, err := a.Store.ListVirtualKeys(r.Context(), r.URL.Query().Get("app_id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, keys)
}

func (a *AdminAPI) createVirtualKey(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	vk, err := a.Store.CreateVirtualKey(r.Context(), chi.URLParam(r, "id"), body.Name)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, vk)
}

func (a *AdminAPI) revokeVirtualKey(w http.ResponseWriter, r *http.Request) {
	if err := a.Store.RevokeVirtualKey(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *AdminAPI) listUpstreamKeys(w http.ResponseWriter, r *http.Request) {
	keys, err := a.Store.ListUpstreamKeys(r.Context(), r.URL.Query().Get("provider"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, keys)
}

func (a *AdminAPI) createUpstreamKey(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Provider string `json:"provider"`
		Name     string `json:"name"`
		APIKey   string `json:"api_key"`
		Priority int    `json:"priority"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid json"})
		return
	}
	uk, err := a.Store.CreateUpstreamKey(r.Context(), store.CreateUpstreamKeyInput{
		Provider: body.Provider, Name: body.Name, APIKey: body.APIKey, Priority: body.Priority,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, uk)
}

func (a *AdminAPI) patchUpstreamKey(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid json"})
		return
	}
	if err := a.Store.UpdateUpstreamKeyStatus(r.Context(), chi.URLParam(r, "id"), body.Status); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *AdminAPI) deleteUpstreamKey(w http.ResponseWriter, r *http.Request) {
	if err := a.Store.DeleteUpstreamKey(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *AdminAPI) usageDaily(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	rows, err := a.Store.ListUsageDaily(r.Context(), r.URL.Query().Get("app_id"), limit)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (a *AdminAPI) usageRequests(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	rows, err := a.Store.ListRecentRequests(r.Context(), r.URL.Query().Get("app_id"), limit)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func writeErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
	case errors.Is(err, store.ErrConflict):
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
	case errors.Is(err, store.ErrInvalidInput):
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
	case errors.Is(err, store.ErrUnauthorized):
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": err.Error()})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if strings.HasPrefix(strings.ToLower(h), "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}
