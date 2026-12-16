// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

package middleware

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/cheaphearom/brown-engine/internal/domain"
	"github.com/cheaphearom/brown-engine/internal/httpx"
)

// KeyChecker is what APIKey needs: service.Auth.
type KeyChecker interface {
	Lookup(ctx context.Context, raw string) (*domain.APIKey, error)
	Touch(id string)
}

type keyCtx struct{}

// KeyFrom returns the API key checked for this call (nil when the call has none).
func KeyFrom(r *http.Request) *domain.APIKey {
	k, _ := r.Context().Value(keyCtx{}).(*domain.APIKey)
	return k
}

// APIKey checks X-API-Key like the POS API: known, not revoked, not expired, scope brown:orders. A call without a
// key (a staff login testing from the admin) goes to noKey, which passes it on for the POS API to check.
func APIKey(auth KeyChecker, noKey http.Handler, log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw := r.Header.Get("X-Api-Key")
			if raw == "" {
				noKey.ServeHTTP(w, r)
				return
			}
			key, err := auth.Lookup(r.Context(), raw)
			if err != nil {
				log.Error("api key lookup failed", "err", err)
				httpx.WriteError(w, http.StatusServiceUnavailable, "The POS database is not answering. Try again shortly.")
				return
			}
			if !key.Usable(time.Now()) {
				httpx.WriteError(w, http.StatusUnauthorized, "Invalid API key")
				return
			}
			if !key.HasScope(domain.ScopeBrownOrders) {
				httpx.WriteError(w, http.StatusForbidden, "API key needs one of the scopes: "+domain.ScopeBrownOrders)
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), keyCtx{}, key)))
		})
	}
}

// RateLimit refuses calls over the per-minute limit for the key and route, with Retry-After.
func RateLimit(l *Limiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if key := KeyFrom(r); key != nil {
				if ok, retry := l.Allow(key.ID + " " + httpx.InfoFrom(r).Route); !ok {
					w.Header().Set("Retry-After", fmt.Sprint(retry))
					httpx.WriteError(w, http.StatusTooManyRequests, "ThrottlerException: Too Many Requests")
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// TouchKey records that the key was used (after it passed every check).
func TouchKey(auth KeyChecker) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if key := KeyFrom(r); key != nil {
				auth.Touch(key.ID)
			}
			next.ServeHTTP(w, r)
		})
	}
}
