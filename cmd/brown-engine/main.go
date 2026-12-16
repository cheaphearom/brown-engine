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
// This file only wires the layers together: config → repository → service → handler, with middleware around the
// handlers. See README.md.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cheaphearom/brown-engine/internal/config"
	"github.com/cheaphearom/brown-engine/internal/handler"
	"github.com/cheaphearom/brown-engine/internal/middleware"
	"github.com/cheaphearom/brown-engine/internal/proxy"
	"github.com/cheaphearom/brown-engine/internal/repository"
	"github.com/cheaphearom/brown-engine/internal/service"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" { // Docker HEALTHCHECK (the image has no curl)
		os.Exit(healthcheck())
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "brown-engine")
	if err := run(log); err != nil {
		log.Error("brown-engine failed", "err", err)
		os.Exit(1)
	}
}

func healthcheck() int {
	resp, err := http.Get("http://127.0.0.1:" + config.Env("PORT", "8080") + "/health")
	if err != nil || resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

func run(log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	db, err := openDB(cfg)
	if err != nil {
		return err
	}
	defer db.Close()

	// repository → service → handler
	auth := service.NewAuth(repository.NewKeys(db), cfg.KeyCache)
	members := service.NewMembers(repository.NewMembers(db), cfg.PointValue)
	orders := service.NewOrders(repository.NewOrders(db))

	router := handler.NewRouter(handler.Deps{
		Health:       handler.NewHealth(db),
		Members:      handler.NewMembers(members, log),
		Orders:       handler.NewOrders(orders, log),
		Proxy:        proxy.New(cfg.PosAPIURL, cfg.PosFallbackURL, cfg.UpstreamTimeout),
		Auth:         auth,
		Limiter:      middleware.NewLimiter(cfg.RateLimitPerMin),
		MaxBodyBytes: cfg.MaxBodyBytes,
		Log:          log,
	})
	srv := &http.Server{Addr: ":" + cfg.Port, Handler: router, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second}

	errc := make(chan error, 1)
	go func() {
		log.Info("brown-engine running", "port", cfg.Port, "posApi", cfg.PosAPIURL, "fallback", cfg.PosFallbackURL)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errc <- err
		}
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	select {
	case err := <-errc:
		return err
	case <-stop:
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
	log.Info("brown-engine stopped")
	return nil
}

func openDB(cfg config.Config) (*pgxpool.Pool, error) {
	pc, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, errors.New("bad DATABASE_URL")
	}
	pc.MaxConns = cfg.DBMaxConns
	return pgxpool.NewWithConfig(context.Background(), pc)
}
