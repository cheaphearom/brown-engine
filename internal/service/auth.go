// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"
	"time"

	"github.com/cheaphearom/brown-engine/internal/domain"
)

// Auth looks API keys up and keeps them for a short time, so a rush of calls does not read api_keys every time.
// A key revoked in the POS stops working here within the cache time.
type Auth struct {
	repo     KeyRepository
	ttl      time.Duration
	now      func() time.Time
	mu       sync.Mutex
	cache    map[string]cachedKey
	lastUsed map[string]time.Time
}

type cachedKey struct {
	key   *domain.APIKey // nil: no such key
	until time.Time
}

const (
	missingKeyTTL = 10 * time.Second // wrong keys are remembered too, so they cannot flood the database
	maxCachedKeys = 10000
)

func NewAuth(repo KeyRepository, ttl time.Duration) *Auth {
	return &Auth{repo: repo, ttl: ttl, now: time.Now, cache: map[string]cachedKey{}, lastUsed: map[string]time.Time{}}
}

// HashKey is how the POS stores keys: sha256, hex.
func HashKey(raw string) string {
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:])
}

// Lookup returns the key, or nil when there is no such key. An error means the database did not answer.
func (a *Auth) Lookup(ctx context.Context, raw string) (*domain.APIKey, error) {
	h := HashKey(raw)
	now := a.now()
	a.mu.Lock()
	if c, ok := a.cache[h]; ok && now.Before(c.until) {
		a.mu.Unlock()
		return c.key, nil
	}
	a.mu.Unlock()

	k, err := a.repo.FindByHash(ctx, h)
	if errors.Is(err, domain.ErrNotFound) {
		k, err = nil, nil
	}
	if err != nil {
		return nil, err
	}
	ttl := a.ttl
	if k == nil {
		ttl = missingKeyTTL
	}
	a.mu.Lock()
	if len(a.cache) > maxCachedKeys {
		a.cache = map[string]cachedKey{}
	}
	a.cache[h] = cachedKey{key: k, until: now.Add(ttl)}
	a.mu.Unlock()
	return k, nil
}

// Touch records last_used_at like the POS API: at most once a minute per key, without holding up the call.
func (a *Auth) Touch(id string) {
	now := a.now()
	a.mu.Lock()
	if t, ok := a.lastUsed[id]; ok && now.Sub(t) < time.Minute {
		a.mu.Unlock()
		return
	}
	a.lastUsed[id] = now
	a.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = a.repo.TouchLastUsed(ctx, id)
	}()
}
