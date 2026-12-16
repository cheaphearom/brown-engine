// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

package service

import (
	"context"

	"github.com/cheaphearom/brown-engine/internal/domain"
)

// Orders answers order status for the BROWN App.
type Orders struct{ repo OrderRepository }

func NewOrders(repo OrderRepository) *Orders { return &Orders{repo: repo} }

// Get returns domain.ErrInvalid for a bad order number, domain.ErrNotFound when the POS has no such order, and
// domain.ErrForbidden when the key is limited to another store.
func (s *Orders) Get(ctx context.Context, key *domain.APIKey, orderNo string) (*domain.Order, error) {
	if !domain.ValidOrderNo(orderNo) {
		return nil, domain.ErrInvalid
	}
	o, err := s.repo.FindByOrderNo(ctx, orderNo)
	if err != nil {
		return nil, err
	}
	if !key.CanAccessStore(o.Store.ID) {
		return nil, domain.ErrForbidden
	}
	return o, nil
}
