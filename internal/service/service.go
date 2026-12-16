// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

// Package service holds what brown-engine does with a call, between the HTTP handlers and the database. Each
// service depends on a small repository interface, so it can be tested without a database.
package service

import (
	"context"

	"github.com/cheaphearom/brown-engine/internal/domain"
)

// KeyRepository is what Auth needs from the database.
type KeyRepository interface {
	FindByHash(ctx context.Context, hash string) (*domain.APIKey, error)
	TouchLastUsed(ctx context.Context, id string) error
}

// MemberRepository is what Members needs from the database.
type MemberRepository interface {
	FindByBrownID(ctx context.Context, memberID string) (*domain.Member, error)
}

// OrderRepository is what Orders needs from the database.
type OrderRepository interface {
	FindByOrderNo(ctx context.Context, orderNo string) (*domain.Order, error)
}
