// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

// Package middleware wraps the handlers with what every call goes through: the access log, the /brown path check,
// the body size limit, the API key and the per-minute limit.
package middleware

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/cheaphearom/brown-engine/internal/httpx"
)

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) { w.status = code; w.ResponseWriter.WriteHeader(code) }

// Logging writes one JSON line per call: method, route, status, durationMs and via.
func Logging(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ctx, info := httpx.WithInfo(r.Context())
			sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(sw, r.WithContext(ctx))
			log.Info("http_request", "method", r.Method, "route", info.Route, "status", sw.status,
				"durationMs", time.Since(start).Milliseconds(), "via", info.Via)
		})
	}
}
