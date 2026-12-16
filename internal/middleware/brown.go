// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

package middleware

import (
	"bytes"
	"io"
	"net/http"
	"path"
	"strings"

	"github.com/cheaphearom/brown-engine/internal/httpx"
)

// Prefix is the only path brown-engine answers (besides /health).
const Prefix = "/api/v1/brown/"

// RouteOf names a call without its ids, for the rate limit and the log: GET /brown/orders/:orderNo
func RouteOf(method, rest string) string {
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	switch {
	case len(parts) == 2 && parts[0] == "members":
		return method + " /brown/members/:memberId"
	case len(parts) == 2 && parts[0] == "orders":
		return method + " /brown/orders/:orderNo"
	case len(parts) == 3 && parts[0] == "orders" && parts[2] == "status":
		return method + " /brown/orders/:orderNo/status"
	default:
		return method + " /brown/" + strings.Join(parts, "/")
	}
}

// BrownOnly answers 404 for anything outside /api/v1/brown/, and for paths with ./.. or // in them, and names the
// route for the calls it lets through.
func BrownOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if !strings.HasPrefix(p, Prefix) || path.Clean(p) != strings.TrimRight(p, "/") {
			httpx.InfoFrom(r).Route = "other"
			httpx.WriteError(w, http.StatusNotFound, "brown-engine only answers /api/v1/brown/*")
			return
		}
		httpx.InfoFrom(r).Route = RouteOf(r.Method, strings.TrimPrefix(p, Prefix))
		next.ServeHTTP(w, r)
	})
}

// BodyLimit reads the whole body (up to max bytes) before anything else, so it can be passed on unchanged.
func BodyLimit(max int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, max))
			if err != nil {
				httpx.WriteError(w, http.StatusRequestEntityTooLarge, "The request is larger than 2 MB")
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			r.ContentLength = int64(len(body))
			next.ServeHTTP(w, r)
		})
	}
}
