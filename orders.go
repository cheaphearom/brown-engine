// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.
package main

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var orderNoRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$`)

type orderStore struct {
	Code     string  `json:"code"`
	Name     string  `json:"name"`
	OutletID *string `json:"outletId"`
}

// orderView has the same fields as the POS API's GET /brown/orders/:orderNo.
type orderView struct {
	OrderNo       string     `json:"orderNo"`
	SaleID        string     `json:"saleId"`
	ReceiptNo     string     `json:"receiptNo"`
	QueueNo       *string    `json:"queueNo"`
	Status        string     `json:"status"`
	KitchenStatus string     `json:"kitchenStatus"`
	Total         float64    `json:"total"`
	Store         orderStore `json:"store"`
	CreatedAt     isoTime    `json:"createdAt"`
	ReadyAt       isoTime    `json:"readyAt"`
	CollectedAt   isoTime    `json:"collectedAt"`
	storeID       string
}

// brownStatus: the order's state as the BROWN App shows it. Must match brownStatus() in the POS API (brown-orders.ts);
// the contract test compares both.
func brownStatus(saleStatus, kitchenStatus string) string {
	if saleStatus == "VOIDED" || kitchenStatus == "CANCELLED" {
		return "cancelled"
	}
	if saleStatus == "REFUNDED" {
		return "refunded"
	}
	switch kitchenStatus {
	case "PREPARING":
		return "preparing"
	case "READY":
		return "ready"
	case "COMPLETED":
		return "collected"
	default: // NEW, or a store without a kitchen screen
		return "received"
	}
}

func loadOrder(ctx context.Context, db *pgxpool.Pool, orderNo string) (*orderView, error) {
	v := &orderView{OrderNo: orderNo}
	var saleStatus, amount string
	var created time.Time
	var ready, completed *time.Time
	err := db.QueryRow(ctx, `
		SELECT s.id::text, s.receipt_no, s.queue_no, s.status::text, s.kitchen_status::text, s.amount_due::text,
		       s.created_at, s.ready_at, s.completed_at, s.store_id::text, st.code, st.name, st.external_id
		FROM sales s JOIN stores st ON st.id = s.store_id
		WHERE s.client_ref = $1`, "brown-"+orderNo,
	).Scan(&v.SaleID, &v.ReceiptNo, &v.QueueNo, &saleStatus, &v.KitchenStatus, &amount,
		&created, &ready, &completed, &v.storeID, &v.Store.Code, &v.Store.Name, &v.Store.OutletID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	v.Status = brownStatus(saleStatus, v.KitchenStatus)
	v.Total, _ = strconv.ParseFloat(amount, 64)
	v.CreatedAt = isoTime{&created}
	v.ReadyAt = isoTime{ready}
	v.CollectedAt = isoTime{completed}
	return v, nil
}
