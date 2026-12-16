// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

package handler

import (
	"log/slog"
	"net/http"

	"github.com/cheaphearom/brown-engine/internal/middleware"
)

// Deps is everything the router needs.
type Deps struct {
	Health       http.Handler
	Members      http.Handler
	Orders       http.Handler
	Proxy        http.Handler // passes a call on to the POS API
	Auth         middleware.KeyChecker
	Limiter      *middleware.Limiter
	MaxBodyBytes int64
	Log          *slog.Logger
}

// NewRouter builds brown-engine's whole HTTP handler:
//
//	/health                                     Health
//	/api/v1/brown/*  → path check, body limit, API key, rate limit, then
//	    GET  /api/v1/brown/members/{memberId}   Members (from the database)
//	    GET  /api/v1/brown/orders/{orderNo}     Orders (from the database)
//	    everything else                         Proxy (brown-api, or api)
//	anything else                               404
func NewRouter(d Deps) http.Handler {
	brown := http.NewServeMux()
	brown.Handle("GET "+middleware.Prefix+"members/{memberId}", d.Members)
	brown.Handle("GET "+middleware.Prefix+"orders/{orderNo}", d.Orders)
	brown.Handle(middleware.Prefix, d.Proxy)

	brownChain := middleware.Chain(brown,
		middleware.BrownOnly,
		middleware.BodyLimit(d.MaxBodyBytes),
		middleware.APIKey(d.Auth, d.Proxy, d.Log),
		middleware.RateLimit(d.Limiter),
		middleware.TouchKey(d.Auth),
	)
	// Not a ServeMux at the top: it would redirect paths like /api/v1/brown/../products instead of refusing them.
	root := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			d.Health.ServeHTTP(w, r)
			return
		}
		brownChain.ServeHTTP(w, r)
	})
	return middleware.Logging(d.Log)(root)
}
