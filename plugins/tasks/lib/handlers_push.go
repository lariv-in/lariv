package lib

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
)

func pushVAPID(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFrom(app)
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	settings := ensureSettings(r.Context(), pool, pushState(app))
	if !settings.enabled() {
		http.Error(w, "push is not configured", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, settings.PublicKey)
}

func pushSubscribe(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFromBus(app, r.Context())
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	pool, err := poolFrom(app)
	if err != nil {
		serverError(w, err)
		return
	}
	var body struct {
		Endpoint string `json:"endpoint"`
		Keys     struct {
			P256dh string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil || strings.TrimSpace(body.Endpoint) == "" {
		http.Error(w, "endpoint is required", http.StatusUnprocessableEntity)
		return
	}
	now := time.Now().UTC()
	_, err = pool.Exec(r.Context(), `INSERT INTO tasks.task_push_subscriptions
		(created_at, updated_at, user_id, endpoint, p256dh, auth)
		VALUES ($1, $1, $2, $3, $4, $5)
		ON CONFLICT (endpoint) DO UPDATE SET updated_at = $1, user_id = $2, p256dh = $4, auth = $5`,
		now, actor.UserID, strings.TrimSpace(body.Endpoint), body.Keys.P256dh, body.Keys.Auth)
	if err != nil {
		serverError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func pushUnsubscribe(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFrom(app)
	if err != nil {
		serverError(w, err)
		return
	}
	var body struct {
		Endpoint string `json:"endpoint"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil || strings.TrimSpace(body.Endpoint) == "" {
		http.Error(w, "endpoint is required", http.StatusUnprocessableEntity)
		return
	}
	if _, err := pool.Exec(r.Context(), `DELETE FROM tasks.task_push_subscriptions WHERE endpoint = $1`, strings.TrimSpace(body.Endpoint)); err != nil {
		serverError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
