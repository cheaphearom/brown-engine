// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

package domain

import (
	"math/big"
	"regexp"
)

var memberIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

// ValidMemberID: a BROWN member id is letters, digits, _ or -, up to 40.
func ValidMemberID(id string) bool { return memberIDRe.MatchString(id) }

// MemberType is a customer_types row (STAFF, ISI…).
type MemberType struct {
	ID       string
	Code     string
	Name     string
	IsActive bool
}

// WalletCard is one of the member's active wallet cards.
type WalletCard struct {
	CardNumber string
	Balance    *big.Rat
}

// Last4 is what the app may show of the card number.
func (w WalletCard) Last4() string {
	if len(w.CardNumber) > 4 {
		return w.CardNumber[len(w.CardNumber)-4:]
	}
	return w.CardNumber
}

// Member is a POS customer linked to a BROWN member id.
type Member struct {
	ID            string
	BrownMemberID *string
	Code          string
	Name          string
	Phone         *string
	Email         *string
	Points        int64
	IsActive      bool
	Type          *MemberType // nil = no type
	Wallets       []WalletCard
}

// ActiveType is the member's type if it is switched on; a switched-off type counts as none.
func (m *Member) ActiveType() *MemberType {
	if m.Type != nil && m.Type.IsActive {
		return m.Type
	}
	return nil
}

// PointsValue: points × the point value, rounded down to cents (valueOfPoints in the POS API).
func (m *Member) PointsValue(pointValue *big.Rat) float64 {
	return RoundCents(new(big.Rat).Mul(big.NewRat(m.Points, 1), pointValue), false)
}

// WalletBalance: the money on all active wallet cards, to the nearest cent.
func (m *Member) WalletBalance() float64 {
	total := new(big.Rat)
	for _, w := range m.Wallets {
		total.Add(total, w.Balance)
	}
	return RoundCents(total, true)
}

// RoundCents rounds to 2 decimals: down (floor) or to the nearest cent.
func RoundCents(r *big.Rat, nearest bool) float64 {
	cents := new(big.Rat).Mul(r, big.NewRat(100, 1))
	n, d := cents.Num(), cents.Denom()
	q, m := new(big.Int).QuoRem(n, d, new(big.Int))
	if m.Sign() < 0 { // floor for negative numbers
		q.Sub(q, big.NewInt(1))
		m.Add(m, d)
	}
	if nearest && new(big.Int).Mul(m, big.NewInt(2)).Cmp(d) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	f, _ := new(big.Rat).SetFrac(q, big.NewInt(100)).Float64()
	return f
}
