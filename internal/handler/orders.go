// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

package handler

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/cheaphearom/brown-engine/internal/domain"
	"github.com/cheaphearom/brown-engine/internal/httpx"
	"github.com/cheaphearom/brown-engine/internal/middleware"
	"github.com/cheaphearom/brown-engine/internal/service"
)

// Orders answers GET /api/v1/brown/orders/{orderNo}.
type Orders struct {
	svc *service.Orders
	log *slog.Logger
}

func NewOrders(svc *service.Orders, log *slog.Logger) *Orders { return &Orders{svc: svc, log: log} }

type orderStoreJSON struct {
	Code     string  `json:"code"`
	Name     string  `json:"name"`
	OutletID *string `json:"outletId"`
}

// orderJSON has the same fields as the POS API's GET /brown/orders/:orderNo.
type orderJSON struct {
	OrderNo       string         `json:"orderNo"`
	SaleID        string         `json:"saleId"`
	ReceiptNo     string         `json:"receiptNo"`
	QueueNo       *string        `json:"queueNo"`
	Status        string         `json:"status"`
	KitchenStatus string         `json:"kitchenStatus"`
	Total         float64        `json:"total"`
	Store         orderStoreJSON `json:"store"`
	CreatedAt     httpx.ISOTime  `json:"createdAt"`
	ReadyAt       httpx.ISOTime  `json:"readyAt"`
	CollectedAt   httpx.ISOTime  `json:"collectedAt"`
}

func toOrderJSON(o *domain.Order) orderJSON {
	return orderJSON{
		OrderNo: o.OrderNo, SaleID: o.SaleID, ReceiptNo: o.ReceiptNo, QueueNo: o.QueueNo,
		Status: o.Status(), KitchenStatus: o.KitchenStatus, Total: o.Total,
		Store:     orderStoreJSON{Code: o.Store.Code, Name: o.Store.Name, OutletID: o.Store.OutletID},
		CreatedAt: httpx.ISOTime{T: &o.CreatedAt}, ReadyAt: httpx.ISOTime{T: o.ReadyAt}, CollectedAt: httpx.ISOTime{T: o.CompletedAt},
	}
}

func (h *Orders) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	no := r.PathValue("orderNo")
	o, err := h.svc.Get(r.Context(), middleware.KeyFrom(r), no)
	switch {
	case errors.Is(err, domain.ErrInvalid):
		httpx.WriteError(w, http.StatusBadRequest, "Bad order number")
	case errors.Is(err, domain.ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "No BROWN order "+no)
	case errors.Is(err, domain.ErrForbidden):
		httpx.WriteError(w, http.StatusForbidden, "You do not have access to this store")
	case err != nil:
		h.log.Error("order lookup failed", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "Internal server error")
	default:
		httpx.WriteJSON(w, http.StatusOK, toOrderJSON(o))
	}
}
