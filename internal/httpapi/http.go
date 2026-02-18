package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/MyNameIsWhaaat/delayed-notifier/internal/store"
)

type API struct {
	store *store.PGStore
}

func New(s *store.PGStore) *API { return &API{store: s} }

func (a *API) Register(mux *http.ServeMux) {
	mux.HandleFunc("/notify", a.handleNotify)
	mux.HandleFunc("/notify/", a.handleNotifyByID)
}

func (a *API) handleNotify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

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

	resp := map[string]any{
		"id":     id,
		"status": "scheduled",
	}
	writeJSON(w, http.StatusCreated, resp)
}

func (a *API) handleNotifyByID(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/notify/")
	if id == "" {
		http.NotFound(w, r)
		return
	}

	switch r.Method {
	case http.MethodGet:
		n, err := a.store.Get(r.Context(), id)
		if err != nil {
			http.NotFound(w, r)
			return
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