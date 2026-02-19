package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/MyNameIsWhaaat/delayed-notifier/internal/cache"
	"github.com/MyNameIsWhaaat/delayed-notifier/internal/store"
)

type API struct {
	store *store.PGStore
	cache  *cache.Cache
}

func New(s *store.PGStore, c *cache.Cache) *API { return &API{store: s, cache: c} }

func (a *API) Register(mux *http.ServeMux) {
	mux.HandleFunc("/notify", a.handleNotify)
	mux.HandleFunc("/notify/", a.handleNotifyByID)
}

func (a *API) handleNotify(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		var req store.CreateParams
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		if req.Channel == "" || req.Recipient == "" || len(req.Payload) == 0 {
			http.Error(w, "missing fields", http.StatusBadRequest)
			return
		}
		if req.SendAt.IsZero() {
			http.Error(w, "send_at required (RFC3339)", http.StatusBadRequest)
			return
		}

		id, err := a.store.Create(r.Context(), req)
		if err != nil {
			http.Error(w, "db error", http.StatusInternalServerError)
			return
		}

		resp := map[string]any{"id": id, "status": "scheduled"}
		writeJSON(w, http.StatusCreated, resp)

	case http.MethodGet:
		limit := 50
		if v := r.URL.Query().Get("limit"); v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				limit = n
			}
		}

		items, err := a.store.ListRecent(r.Context(), limit)
		if err != nil {
			http.Error(w, "db error", http.StatusInternalServerError)
			return
		}

		// отдаём ровно тем же форматом, что GET /notify/{id}
		out := make([]map[string]any, 0, len(items))
		for _, n := range items {
			out = append(out, map[string]any{
				"id":              n.ID,
				"status":          n.Status,
				"channel":         n.Channel,
				"recipient":       n.Recipient,
				"payload":         json.RawMessage(n.Payload),
				"send_at":         n.SendAt.Format(time.RFC3339),
				"next_attempt_at": n.NextAttemptAt.Format(time.RFC3339),
				"attempts":        n.Attempts,
				"last_error":      n.LastError,
			})
		}
		writeJSON(w, http.StatusOK, out)

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *API) handleNotifyByID(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/notify/")
	if id == "" {
		http.NotFound(w, r)
		return
	}

	switch r.Method {
	case http.MethodGet:
		if a.cache != nil {
			if n, ok, err := a.cache.GetNotification(context.Background(), id); err == nil && ok {
				resp := map[string]any{
					"id":              n.ID,
					"status":          n.Status,
					"channel":         n.Channel,
					"recipient":       n.Recipient,
					"payload":         json.RawMessage(n.Payload),
					"send_at":         n.SendAt.Format(time.RFC3339),
					"next_attempt_at": n.NextAttemptAt.Format(time.RFC3339),
					"attempts":        n.Attempts,
					"last_error":      n.LastError,
				}
				writeJSON(w, http.StatusOK, resp)
				return
			}
		}

		n, err := a.store.Get(r.Context(), id)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if a.cache != nil {
			_ = a.cache.SetNotification(context.Background(), n, 24*time.Hour)
		}
		resp := map[string]any{
			"id":              n.ID,
			"status":          n.Status,
			"channel":         n.Channel,
			"recipient":       n.Recipient,
			"payload":         json.RawMessage(n.Payload),
			"send_at":         n.SendAt.Format(time.RFC3339),
			"next_attempt_at": n.NextAttemptAt.Format(time.RFC3339),
			"attempts":        n.Attempts,
			"last_error":      n.LastError,
		}
		writeJSON(w, http.StatusOK, resp)

	case http.MethodDelete:
		if err := a.store.Cancel(r.Context(), id); err != nil {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusNoContent)

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}