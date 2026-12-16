// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

// Package repository reads and writes the POS database (PostgreSQL, through pgx). It turns rows into domain types
// and nothing more: rules live in domain and service.
package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cheaphearom/brown-engine/internal/domain"
)

// Keys reads api_keys.
type Keys struct{ db *pgxpool.Pool }

func NewKeys(db *pgxpool.Pool) *Keys { return &Keys{db: db} }

// FindByHash returns domain.ErrNotFound when no key has that sha256.
func (r *Keys) FindByHash(ctx context.Context, hash string) (*domain.APIKey, error) {
	k := &domain.APIKey{}
	var revoked *time.Time
	err := r.db.QueryRow(ctx,
		`SELECT id::text, scopes, store_id::text, expires_at, revoked_at FROM api_keys WHERE key_hash = $1`, hash,
	).Scan(&k.ID, &k.Scopes, &k.StoreID, &k.ExpiresAt, &revoked)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	k.Revoked = revoked != nil
	return k, nil
}

// TouchLastUsed sets last_used_at to now.
func (r *Keys) TouchLastUsed(ctx context.Context, id string) error {
	_, err := r.db.Exec(ctx, `UPDATE api_keys SET last_used_at = now() WHERE id = $1::uuid`, id)
	return err
}
