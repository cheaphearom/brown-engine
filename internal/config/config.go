// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

// Package config reads brown-engine's settings from environment variables (see README.md).
package config

import (
	"fmt"
	"math/big"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds every setting brown-engine runs with.
type Config struct {
	Port            string
	DatabaseURL     string
	DBMaxConns      int32
	PosAPIURL       string // where quotes, orders and other writes go: brown-api (the Node copy)
	PosFallbackURL  string // used when PosAPIURL cannot be reached at all: api
	RateLimitPerMin int
	PointValue      *big.Rat // LOYALTY_POINT_VALUE: what one point is worth, the same as the POS API
	KeyCache        time.Duration
	UpstreamTimeout time.Duration
	MaxBodyBytes    int64
}

// Load reads the settings and checks the required ones.
func Load() (Config, error) {
	c := Config{
		Port:            Env("PORT", "8080"),
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		DBMaxConns:      int32(envInt("DB_MAX_CONNS", 5)),
		PosAPIURL:       strings.TrimRight(Env("POS_API_URL", "http://brown-api:3000"), "/"),
		PosFallbackURL:  strings.TrimRight(Env("POS_API_FALLBACK_URL", "http://api:3000"), "/"),
		RateLimitPerMin: envInt("BROWN_RATE_LIMIT_PER_MINUTE", 3000),
		KeyCache:        time.Duration(envInt("KEY_CACHE_SECONDS", 30)) * time.Second,
		UpstreamTimeout: time.Duration(envInt("UPSTREAM_TIMEOUT_SECONDS", 60)) * time.Second,
		MaxBodyBytes:    2 << 20,
	}
	if c.DatabaseURL == "" {
		return c, fmt.Errorf("DATABASE_URL is not set")
	}
	c.DatabaseURL = CleanDatabaseURL(c.DatabaseURL)
	pv, ok := new(big.Rat).SetString(Env("LOYALTY_POINT_VALUE", "0.01"))
	if !ok || pv.Sign() < 0 {
		return c, fmt.Errorf("LOYALTY_POINT_VALUE is not a number")
	}
	c.PointValue = pv
	if c.DBMaxConns < 1 {
		c.DBMaxConns = 1
	}
	return c, nil
}

// CleanDatabaseURL drops the Prisma-only settings (schema, connection_limit, pool_timeout), so the same
// DATABASE_URL as the POS API can be used.
func CleanDatabaseURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	q := u.Query()
	for _, k := range []string{"schema", "connection_limit", "pool_timeout", "pgbouncer", "socket_timeout"} {
		q.Del(k)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// Env returns the variable, or def when it is empty.
func Env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func envInt(k string, def int) int {
	if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv(k))); err == nil {
		return v
	}
	return def
}
