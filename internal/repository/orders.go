// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

package repository

import (
	"context"
	"errors"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cheaphearom/brown-engine/internal/domain"
)

// Orders reads BROWN orders: sales whose client_ref is brown-<orderNo>.
type Orders struct{ db *pgxpool.Pool }

func NewOrders(db *pgxpool.Pool) *Orders { return &Orders{db: db} }

// FindByOrderNo returns domain.ErrNotFound when the POS has no such order.
func (r *Orders) FindByOrderNo(ctx context.Context, orderNo string) (*domain.Order, error) {
	o := &domain.Order{OrderNo: orderNo}
	var amount string
	err := r.db.QueryRow(ctx, `
		SELECT s.id::text, s.receipt_no, s.queue_no, s.status::text, s.kitchen_status::text, s.amount_due::text,
		       s.created_at, s.ready_at, s.completed_at, s.store_id::text, st.code, st.name, st.external_id
		FROM sales s JOIN stores st ON st.id = s.store_id
		WHERE s.client_ref = $1`, domain.SaleRef(orderNo),
	).Scan(&o.SaleID, &o.ReceiptNo, &o.QueueNo, &o.SaleStatus, &o.KitchenStatus, &amount,
		&o.CreatedAt, &o.ReadyAt, &o.CompletedAt, &o.Store.ID, &o.Store.Code, &o.Store.Name, &o.Store.OutletID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	o.Total, _ = strconv.ParseFloat(amount, 64)
	return o, nil
}
