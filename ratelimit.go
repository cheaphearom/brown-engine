// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.
package main

import (
	"sync"
	"time"
)

// rateLimiter counts calls per API key and endpoint in one-minute windows, like the POS API's
// BROWN_RATE_LIMIT_PER_MINUTE: one key carries every outlet's traffic, so the limit is per endpoint.
type rateLimiter struct {
	limit   int
	mu      sync.Mutex
	window  int64
	counts  map[string]int
	nowFunc func() time.Time
}

func newRateLimiter(limit int) *rateLimiter {
	return &rateLimiter{limit: limit, counts: map[string]int{}, nowFunc: time.Now}
}

// allow reports whether one more call is allowed, and the seconds until the window resets.
func (r *rateLimiter) allow(key string) (bool, int) {
	if r.limit <= 0 {
		return true, 0
	}
	now := r.nowFunc()
	w := now.Unix() / 60
	r.mu.Lock()
	defer r.mu.Unlock()
	if w != r.window {
		r.window = w
		r.counts = map[string]int{}
	}
	if r.counts[key] >= r.limit {
		return false, int(60 - now.Unix()%60)
	}
	r.counts[key]++
	return true, 0
}
