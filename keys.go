// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// apiKey is a row of api_keys, as the POS API checks it (sha256 of the key, not revoked, not expired).
type apiKey struct {
	ID        string
	Scopes    []string
	StoreID   *string // nil = all stores
	ExpiresAt *time.Time
	Revoked   bool
}

func (k *apiKey) usable(now time.Time) bool {
	return k != nil && !k.Revoked && (k.ExpiresAt == nil || k.ExpiresAt.After(now))
}

// hasScope: brown:orders (or *) is what every /brown call needs.
func (k *apiKey) hasScope(s string) bool {
	return slices.Contains(k.Scopes, s) || slices.Contains(k.Scopes, "*")
}

func (k *apiKey) canAccessStore(storeID string) bool {
	return k.StoreID == nil || *k.StoreID == storeID
}

type cachedKey struct {
	key   *apiKey // nil: no such key
	until time.Time
}

// keyStore looks keys up in the database and keeps them for a short time, so a rush of calls does not
// read api_keys every time. A key revoked in the POS stops working here within KEY_CACHE_SECONDS.
type keyStore struct {
	db       *pgxpool.Pool
	ttl      time.Duration
	mu       sync.Mutex
	cache    map[string]cachedKey
	lastUsed map[string]time.Time
}

func newKeyStore(db *pgxpool.Pool, ttl time.Duration) *keyStore {
	return &keyStore{db: db, ttl: ttl, cache: map[string]cachedKey{}, lastUsed: map[string]time.Time{}}
}

func hashKey(raw string) string {
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:])
}

func (s *keyStore) lookup(ctx context.Context, raw string) (*apiKey, error) {
	h := hashKey(raw)
	now := time.Now()
	s.mu.Lock()
	if c, ok := s.cache[h]; ok && now.Before(c.until) {
		s.mu.Unlock()
		return c.key, nil
	}
	s.mu.Unlock()

	k := &apiKey{}
	var revoked *time.Time
	err := s.db.QueryRow(ctx,
		`SELECT id::text, scopes, store_id::text, expires_at, revoked_at FROM api_keys WHERE key_hash = $1`, h,
	).Scan(&k.ID, &k.Scopes, &k.StoreID, &k.ExpiresAt, &revoked)
	if errors.Is(err, pgx.ErrNoRows) {
		k = nil
	} else if err != nil {
		return nil, err
	} else {
		k.Revoked = revoked != nil
	}
	ttl := s.ttl
	if k == nil {
		ttl = 10 * time.Second // wrong keys are remembered too, so they cannot flood the database
	}
	s.mu.Lock()
	if len(s.cache) > 10000 {
		s.cache = map[string]cachedKey{}
	}
	s.cache[h] = cachedKey{key: k, until: now.Add(ttl)}
	s.mu.Unlock()
	return k, nil
}

// touch records last_used_at like the POS API, at most once a minute per key and without holding up the call.
func (s *keyStore) touch(id string) {
	now := time.Now()
	s.mu.Lock()
	if t, ok := s.lastUsed[id]; ok && now.Sub(t) < time.Minute {
		s.mu.Unlock()
		return
	}
	s.lastUsed[id] = now
	s.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = s.db.Exec(ctx, `UPDATE api_keys SET last_used_at = now() WHERE id = $1::uuid`, id)
	}()
}
