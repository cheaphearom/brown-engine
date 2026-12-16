// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

// Package handler turns HTTP calls into service calls and service answers into JSON shaped exactly like the
// POS API's answers.
package handler

import (
	"errors"
	"log/slog"
	"math/big"
	"net/http"

	"github.com/cheaphearom/brown-engine/internal/domain"
	"github.com/cheaphearom/brown-engine/internal/httpx"
	"github.com/cheaphearom/brown-engine/internal/service"
)

// Members answers GET /api/v1/brown/members/{memberId}.
type Members struct {
	svc *service.Members
	log *slog.Logger
}

func NewMembers(svc *service.Members, log *slog.Logger) *Members { return &Members{svc: svc, log: log} }

type memberTypeJSON struct {
	ID       string `json:"id"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	IsActive bool   `json:"isActive"`
}

type walletJSON struct {
	Last4   string  `json:"last4"`
	Balance float64 `json:"balance"`
}

// memberJSON has the same fields as the POS API's answer (memberCard in brown-members.ts).
type memberJSON struct {
	ID            string          `json:"id"`
	MemberID      *string         `json:"memberId"`
	Code          string          `json:"code"`
	Name          string          `json:"name"`
	Phone         *string         `json:"phone"`
	Email         *string         `json:"email"`
	Points        int64           `json:"points"`
	PointsValue   float64         `json:"pointsValue"`
	WalletBalance float64         `json:"walletBalance"`
	Wallets       []walletJSON    `json:"wallets"`
	TypeID        *string         `json:"typeId"`
	Type          *memberTypeJSON `json:"type"`
	IsActive      bool            `json:"isActive"`
}

func toMemberJSON(m *domain.Member, pointValue *big.Rat) memberJSON {
	out := memberJSON{
		ID: m.ID, MemberID: m.BrownMemberID, Code: m.Code, Name: m.Name, Phone: m.Phone, Email: m.Email,
		Points: m.Points, PointsValue: m.PointsValue(pointValue), WalletBalance: m.WalletBalance(),
		Wallets: []walletJSON{}, IsActive: m.IsActive,
	}
	for _, w := range m.Wallets {
		f, _ := w.Balance.Float64()
		out.Wallets = append(out.Wallets, walletJSON{Last4: w.Last4(), Balance: f})
	}
	if t := m.ActiveType(); t != nil {
		out.TypeID = &t.ID
		out.Type = &memberTypeJSON{ID: t.ID, Code: t.Code, Name: t.Name, IsActive: true}
	}
	return out
}

func (h *Members) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("memberId")
	m, err := h.svc.Get(r.Context(), id)
	switch {
	case errors.Is(err, domain.ErrInvalid):
		httpx.WriteError(w, http.StatusBadRequest, "memberId: letters, digits, _ or -, up to 40")
	case errors.Is(err, domain.ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "No POS member for BROWN member "+id)
	case err != nil:
		h.log.Error("member lookup failed", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "Internal server error")
	default:
		httpx.WriteJSON(w, http.StatusOK, toMemberJSON(m, h.svc.PointValue()))
	}
}
