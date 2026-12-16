// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

package domain

import (
	"regexp"
	"time"
)

var orderNoRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$`)

// ValidOrderNo: a BROWN order number is up to 40 letters, digits, ., _ or -.
func ValidOrderNo(no string) bool { return orderNoRe.MatchString(no) }

// SaleRef is how a BROWN order is stored on its sale (sales.client_ref).
func SaleRef(orderNo string) string { return "brown-" + orderNo }

// OrderStore is the store a BROWN order was sent to.
type OrderStore struct {
	ID       string
	Code     string
	Name     string
	OutletID *string // BROWN's idoutlet
}

// Order is a BROWN App order, as the POS keeps it (a sale).
type Order struct {
	OrderNo       string
	SaleID        string
	ReceiptNo     string
	QueueNo       *string
	SaleStatus    string
	KitchenStatus string
	Total         float64
	Store         OrderStore
	CreatedAt     time.Time
	ReadyAt       *time.Time
	CompletedAt   *time.Time
}

// Status is the order's state as the BROWN App shows it.
func (o *Order) Status() string { return BrownStatus(o.SaleStatus, o.KitchenStatus) }

// BrownStatus must match brownStatus() in the POS API (brown-orders.ts); the contract test compares both.
func BrownStatus(saleStatus, kitchenStatus string) string {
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
