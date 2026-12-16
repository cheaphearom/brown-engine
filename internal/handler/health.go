// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/cheaphearom/brown-engine/internal/httpx"
)

// Pinger is the database check /health needs (pgxpool.Pool has it).
type Pinger interface {
	Ping(ctx context.Context) error
}

// Health answers 200 when the database answers, 503 when it does not.
type Health struct{ db Pinger }

func NewHealth(db Pinger) *Health { return &Health{db: db} }

func (h *Health) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	httpx.InfoFrom(r).Route = "/health"
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := h.db.Ping(ctx); err != nil {
		httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "error", "service": "brown-engine", "database": "down"})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "brown-engine"})
}
