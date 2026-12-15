// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.
package main

import (
	"encoding/json"
	"math/big"
	"testing"
	"time"
)

func TestBrownStatus(t *testing.T) {
	cases := []struct{ sale, kitchen, want string }{
		{"COMPLETED", "NEW", "received"},
		{"COMPLETED", "NONE", "received"},
		{"COMPLETED", "PREPARING", "preparing"},
		{"COMPLETED", "READY", "ready"},
		{"COMPLETED", "COMPLETED", "collected"},
		{"COMPLETED", "CANCELLED", "cancelled"},
		{"VOIDED", "NEW", "cancelled"},
		{"REFUNDED", "COMPLETED", "refunded"},
	}
	for _, c := range cases {
		if got := brownStatus(c.sale, c.kitchen); got != c.want {
			t.Errorf("brownStatus(%s, %s) = %s, want %s", c.sale, c.kitchen, got, c.want)
		}
	}
}

func TestPointsValueRoundsDown(t *testing.T) {
	v := big.NewRat(1, 100) // 0.01
	for points, want := range map[int64]float64{0: 0, 120: 1.2, 999: 9.99, 1: 0.01} {
		if got := pointsValue(points, v); got != want {
			t.Errorf("pointsValue(%d) = %v, want %v", points, got, want)
		}
	}
	if got := pointsValue(7, big.NewRat(15, 1000)); got != 0.1 { // 0.105 → 0.10
		t.Errorf("pointsValue rounds down: got %v", got)
	}
}

func TestRoundCentsNearest(t *testing.T) {
	r, _ := new(big.Rat).SetString("15.505")
	if got := roundCents(r, true); got != 15.51 {
		t.Errorf("got %v", got)
	}
}

func TestRateLimiterPerKeyAndWindow(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	l := newRateLimiter(2)
	l.nowFunc = func() time.Time { return now }
	for i := 0; i < 2; i++ {
		if ok, _ := l.allow("k1 POST /brown/quote"); !ok {
			t.Fatal("first two calls must pass")
		}
	}
	if ok, retry := l.allow("k1 POST /brown/quote"); ok || retry <= 0 {
		t.Fatal("third call in the minute must be refused with Retry-After")
	}
	if ok, _ := l.allow("k1 POST /brown/orders"); !ok {
		t.Fatal("another endpoint has its own count")
	}
	now = now.Add(61 * time.Second)
	if ok, _ := l.allow("k1 POST /brown/quote"); !ok {
		t.Fatal("a new minute starts again")
	}
}

func TestRouteOf(t *testing.T) {
	for in, want := range map[string]string{
		"members/B1":        "GET /brown/members/:memberId",
		"orders/X-1":        "GET /brown/orders/:orderNo",
		"orders/X-1/status": "GET /brown/orders/:orderNo/status",
		"quote":             "GET /brown/quote",
		"orders":            "GET /brown/orders",
	} {
		if got := routeOf("GET", in); got != want {
			t.Errorf("routeOf(%s) = %s, want %s", in, got, want)
		}
	}
}

func TestIsoTimeLikeTheAPI(t *testing.T) {
	ts := time.Date(2026, 12, 15, 10, 9, 56, 123_000_000, time.FixedZone("ICT", 7*3600))
	b, _ := json.Marshal(isoTime{&ts})
	if string(b) != `"2026-12-15T03:09:56.123Z"` {
		t.Errorf("got %s", b)
	}
	b, _ = json.Marshal(isoTime{})
	if string(b) != "null" {
		t.Errorf("nil time: got %s", b)
	}
}

func TestCleanDatabaseURL(t *testing.T) {
	got := cleanDatabaseURL("postgresql://pos:x@postgres:5432/pos?schema=public&connection_limit=5&pool_timeout=10&sslmode=disable")
	if got != "postgresql://pos:x@postgres:5432/pos?sslmode=disable" {
		t.Errorf("got %s", got)
	}
}

func TestKeyRules(t *testing.T) {
	store := "s1"
	past := time.Now().Add(-time.Hour)
	k := &apiKey{ID: "k", Scopes: []string{"brown:orders"}, StoreID: &store}
	if !k.usable(time.Now()) || !k.hasScope("brown:orders") || !k.canAccessStore("s1") || k.canAccessStore("s2") {
		t.Fatal("basic key rules")
	}
	if (&apiKey{Revoked: true}).usable(time.Now()) || (&apiKey{ExpiresAt: &past}).usable(time.Now()) {
		t.Fatal("revoked or expired keys are not usable")
	}
	if !(&apiKey{Scopes: []string{"*"}}).hasScope("brown:orders") {
		t.Fatal("* allows everything")
	}
}
