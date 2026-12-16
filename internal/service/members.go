// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

package service

import (
	"context"
	"math/big"

	"github.com/cheaphearom/brown-engine/internal/domain"
)

// Members answers member balances for the BROWN App.
type Members struct {
	repo       MemberRepository
	pointValue *big.Rat
}

func NewMembers(repo MemberRepository, pointValue *big.Rat) *Members {
	return &Members{repo: repo, pointValue: pointValue}
}

// PointValue is what one point is worth (LOYALTY_POINT_VALUE).
func (s *Members) PointValue() *big.Rat { return s.pointValue }

// Get returns domain.ErrInvalid for a bad member id and domain.ErrNotFound when the POS has no such member.
func (s *Members) Get(ctx context.Context, memberID string) (*domain.Member, error) {
	if !domain.ValidMemberID(memberID) {
		return nil, domain.ErrInvalid
	}
	return s.repo.FindByBrownID(ctx, memberID)
}
