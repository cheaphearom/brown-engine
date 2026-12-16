// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

package middleware

import (
	"sync"
	"time"
)

// Limiter counts calls per API key and route in one-minute windows, like the POS API's BROWN_RATE_LIMIT_PER_MINUTE:
// one key carries every outlet's traffic, so the limit is per route.
type Limiter struct {
	limit  int
	mu     sync.Mutex
	window int64
	counts map[string]int
	now    func() time.Time
}

// NewLimiter: limit calls per key and route a minute; 0 or less = no limit.
func NewLimiter(limit int) *Limiter {
	return &Limiter{limit: limit, counts: map[string]int{}, now: time.Now}
}

// Allow reports whether one more call is allowed, and the seconds until the window resets.
func (l *Limiter) Allow(key string) (bool, int) {
	if l.limit <= 0 {
		return true, 0
	}
	now := l.now()
	w := now.Unix() / 60
	l.mu.Lock()
	defer l.mu.Unlock()
	if w != l.window {
		l.window = w
		l.counts = map[string]int{}
	}
	if l.counts[key] >= l.limit {
		return false, int(60 - now.Unix()%60)
	}
	l.counts[key]++
	return true, 0
}
