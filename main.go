// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

// brown-engine: the front door for the BROWN App's calls to the LOK POS.
//
//   - checks the API key (scope brown:orders) and the per-minute limit before anything else
//   - answers member balances (GET /api/v1/brown/members/:memberId) and order status
//     (GET /api/v1/brown/orders/:orderNo) straight from the database
//   - passes everything else (checkout quotes, orders, status changes, member updates) to brown-api, the POS API's
//     own copy for BROWN, so prices, promotions and points are worked out by one code base only
//
// See README.md.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const prefix = "/api/v1/brown/"

type server struct {
	cfg     Config
	db      *pgxpool.Pool
	keys    *keyStore
	limiter *rateLimiter
	fwd     *forwarder
	log     *slog.Logger
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" { // Docker HEALTHCHECK (the image has no curl)
		port := env("PORT", "8080")
		resp, err := http.Get("http://127.0.0.1:" + port + "/health")
		if err != nil || resp.StatusCode != 200 {
			os.Exit(1)
		}
		os.Exit(0)
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "brown-engine")
	cfg, err := loadConfig()
	if err != nil {
		log.Error("bad settings", "err", err)
		os.Exit(1)
	}
	pc, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		log.Error("bad DATABASE_URL", "err", err)
		os.Exit(1)
	}
	pc.MaxConns = cfg.DBMaxConns
	db, err := pgxpool.NewWithConfig(context.Background(), pc)
	if err != nil {
		log.Error("database", "err", err)
		os.Exit(1)
	}
	defer db.Close()

	s := &server{cfg: cfg, db: db, keys: newKeyStore(db, cfg.KeyCache), limiter: newRateLimiter(cfg.RateLimitPerMin),
		fwd: newForwarder(cfg.PosAPIURL, cfg.PosFallbackURL, cfg.UpstreamTimeout), log: log}
	srv := &http.Server{Addr: ":" + cfg.Port, Handler: s, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second}

	go func() {
		log.Info("brown-engine running", "port", cfg.Port, "posApi", cfg.PosAPIURL, "fallback", cfg.PosFallbackURL)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("server stopped", "err", err)
			os.Exit(1)
		}
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
	log.Info("brown-engine stopped")
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) { w.status = code; w.ResponseWriter.WriteHeader(code) }

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	sw := &statusWriter{ResponseWriter: w, status: 200}
	route, via := s.handle(sw, r)
	s.log.Info("http_request", "method", r.Method, "route", route, "status", sw.status,
		"durationMs", time.Since(start).Milliseconds(), "via", via)
}

// route names a call without its ids, for the rate limit and the log: GET /brown/orders/:orderNo
func routeOf(method, rest string) string {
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

func (s *server) handle(w http.ResponseWriter, r *http.Request) (route, via string) {
	if r.URL.Path == "/health" {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := s.db.Ping(ctx); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "error", "service": "brown-engine", "database": "down"})
			return "/health", "native"
		}
		writeJSON(w, 200, map[string]any{"status": "ok", "service": "brown-engine"})
		return "/health", "native"
	}
	if !strings.HasPrefix(r.URL.Path, prefix) {
		writeError(w, http.StatusNotFound, "brown-engine only answers /api/v1/brown/*")
		return "other", "native"
	}
	rest := strings.TrimPrefix(r.URL.Path, prefix)
	route = routeOf(r.Method, rest)

	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxBodyBytes)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "The request is larger than 2 MB")
		return route, "native"
	}

	raw := r.Header.Get("X-Api-Key")
	if raw == "" {
		// Staff logins (testing from the admin) are checked by the POS API itself
		return route, s.fwd.forward(w, r, body)
	}
	key, err := s.keys.lookup(r.Context(), raw)
	if err != nil {
		s.log.Error("api key lookup failed", "err", err)
		writeError(w, http.StatusServiceUnavailable, "The POS database is not answering. Try again shortly.")
		return route, "native"
	}
	if !key.usable(time.Now()) {
		writeError(w, http.StatusUnauthorized, "Invalid API key")
		return route, "native"
	}
	if !key.hasScope("brown:orders") {
		writeError(w, http.StatusForbidden, "API key needs one of the scopes: brown:orders")
		return route, "native"
	}
	if ok, retry := s.limiter.allow(key.ID + " " + route); !ok {
		w.Header().Set("Retry-After", fmt.Sprint(retry))
		writeError(w, http.StatusTooManyRequests, "ThrottlerException: Too Many Requests")
		return route, "native"
	}
	s.keys.touch(key.ID)

	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if r.Method == http.MethodGet && len(parts) == 2 && parts[0] == "members" {
		s.getMember(w, r, parts[1])
		return route, "native"
	}
	if r.Method == http.MethodGet && len(parts) == 2 && parts[0] == "orders" {
		s.getOrder(w, r, key, parts[1])
		return route, "native"
	}
	return route, s.fwd.forward(w, r, body)
}

func (s *server) getMember(w http.ResponseWriter, r *http.Request, memberID string) {
	if !memberIDRe.MatchString(memberID) {
		writeError(w, http.StatusBadRequest, "memberId: letters, digits, _ or -, up to 40")
		return
	}
	m, err := loadMember(r.Context(), s.db, memberID, s.cfg.PointValue)
	if errors.Is(err, errNotFound) {
		writeError(w, http.StatusNotFound, "No POS member for BROWN member "+memberID)
		return
	}
	if err != nil {
		s.log.Error("member lookup failed", "err", err)
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	writeJSON(w, 200, m)
}

func (s *server) getOrder(w http.ResponseWriter, r *http.Request, key *apiKey, orderNo string) {
	if !orderNoRe.MatchString(orderNo) {
		writeError(w, http.StatusBadRequest, "Bad order number")
		return
	}
	o, err := loadOrder(r.Context(), s.db, orderNo)
	if errors.Is(err, errNotFound) {
		writeError(w, http.StatusNotFound, "No BROWN order "+orderNo)
		return
	}
	if err != nil {
		s.log.Error("order lookup failed", "err", err)
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if !key.canAccessStore(o.storeID) {
		writeError(w, http.StatusForbidden, "You do not have access to this store")
		return
	}
	writeJSON(w, 200, o)
}
