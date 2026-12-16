// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

package repository

import (
	"context"
	"errors"
	"math/big"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cheaphearom/brown-engine/internal/domain"
)

// Members reads customers, their member type and their active wallet cards.
type Members struct{ db *pgxpool.Pool }

func NewMembers(db *pgxpool.Pool) *Members { return &Members{db: db} }

// FindByBrownID returns domain.ErrNotFound when no customer has that BROWN member id.
func (r *Members) FindByBrownID(ctx context.Context, memberID string) (*domain.Member, error) {
	m := &domain.Member{Wallets: []domain.WalletCard{}}
	var tID, tCode, tName *string
	var tActive *bool
	err := r.db.QueryRow(ctx, `
		SELECT c.id::text, c.brown_member_id, c.code, c.name, c.phone, c.email, c.points, c.is_active,
		       t.id::text, t.code, t.name, t.is_active
		FROM customers c LEFT JOIN customer_types t ON t.id = c.type_id
		WHERE c.brown_member_id = $1`, memberID,
	).Scan(&m.ID, &m.BrownMemberID, &m.Code, &m.Name, &m.Phone, &m.Email, &m.Points, &m.IsActive, &tID, &tCode, &tName, &tActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if tID != nil {
		m.Type = &domain.MemberType{ID: *tID, Code: *tCode, Name: *tName, IsActive: tActive != nil && *tActive}
	}
	rows, err := r.db.Query(ctx, `
		SELECT card_number, balance::text FROM wallet_cards
		WHERE customer_id = $1::uuid AND status = 'ACTIVE' ORDER BY issued_at ASC`, m.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var card, bal string
		if err := rows.Scan(&card, &bal); err != nil {
			return nil, err
		}
		b, ok := new(big.Rat).SetString(bal)
		if !ok {
			b = new(big.Rat)
		}
		m.Wallets = append(m.Wallets, domain.WalletCard{CardNumber: card, Balance: b})
	}
	return m, rows.Err()
}
