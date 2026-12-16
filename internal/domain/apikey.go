// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

package domain

import (
	"slices"
	"time"
)

// ScopeBrownOrders is the scope every /brown call needs (or *).
const ScopeBrownOrders = "brown:orders"

// APIKey is a row of api_keys, checked the way the POS API checks it.
type APIKey struct {
	ID        string
	Scopes    []string
	StoreID   *string // nil = all stores
	ExpiresAt *time.Time
	Revoked   bool
}

// Usable: not revoked and not expired.
func (k *APIKey) Usable(now time.Time) bool {
	return k != nil && !k.Revoked && (k.ExpiresAt == nil || k.ExpiresAt.After(now))
}

// HasScope: the key has the scope, or *.
func (k *APIKey) HasScope(s string) bool {
	return slices.Contains(k.Scopes, s) || slices.Contains(k.Scopes, "*")
}

// CanAccessStore: a key limited to one store sees only that store.
func (k *APIKey) CanAccessStore(storeID string) bool {
	return k.StoreID == nil || *k.StoreID == storeID
}
