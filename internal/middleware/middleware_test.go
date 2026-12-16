// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

package middleware

import (
	"testing"
	"time"
)

func TestLimiterPerKeyAndWindow(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	l := NewLimiter(2)
	l.now = func() time.Time { return now }
	for i := 0; i < 2; i++ {
		if ok, _ := l.Allow("k1 POST /brown/quote"); !ok {
			t.Fatal("first two calls must pass")
		}
	}
	if ok, retry := l.Allow("k1 POST /brown/quote"); ok || retry <= 0 {
		t.Fatal("third call in the minute must be refused with Retry-After")
	}
	if ok, _ := l.Allow("k1 POST /brown/orders"); !ok {
		t.Fatal("another route has its own count")
	}
	now = now.Add(61 * time.Second)
	if ok, _ := l.Allow("k1 POST /brown/quote"); !ok {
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
		if got := RouteOf("GET", in); got != want {
			t.Errorf("RouteOf(%s) = %s, want %s", in, got, want)
		}
	}
}
