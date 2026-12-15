// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.
package main

import (
	"context"
	"errors"
	"math/big"
	"regexp"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var memberIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

type memberType struct {
	ID       string `json:"id"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	IsActive bool   `json:"isActive"`
}

type wallet struct {
	Last4   string  `json:"last4"`
	Balance float64 `json:"balance"`
}

// memberCard has the same fields as the POS API's GET /brown/members/:memberId (memberCard in brown-members.ts).
type memberCard struct {
	ID            string      `json:"id"`
	MemberID      *string     `json:"memberId"`
	Code          string      `json:"code"`
	Name          string      `json:"name"`
	Phone         *string     `json:"phone"`
	Email         *string     `json:"email"`
	Points        int64       `json:"points"`
	PointsValue   float64     `json:"pointsValue"`
	WalletBalance float64     `json:"walletBalance"`
	Wallets       []wallet    `json:"wallets"`
	TypeID        *string     `json:"typeId"`
	Type          *memberType `json:"type"`
	IsActive      bool        `json:"isActive"`
}

var errNotFound = errors.New("not found")

// pointsValue: points × LOYALTY_POINT_VALUE, rounded down to cents (valueOfPoints in the POS API).
func pointsValue(points int64, value *big.Rat) float64 {
	return roundCents(new(big.Rat).Mul(big.NewRat(points, 1), value), false)
}

// roundCents rounds to 2 decimals: down (floor) or to the nearest cent.
func roundCents(r *big.Rat, nearest bool) float64 {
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

func loadMember(ctx context.Context, db *pgxpool.Pool, memberID string, pointValue *big.Rat) (*memberCard, error) {
	c := &memberCard{Wallets: []wallet{}}
	var tID, tCode, tName *string
	var tActive *bool
	err := db.QueryRow(ctx, `
		SELECT c.id::text, c.brown_member_id, c.code, c.name, c.phone, c.email, c.points, c.is_active,
		       t.id::text, t.code, t.name, t.is_active
		FROM customers c LEFT JOIN customer_types t ON t.id = c.type_id
		WHERE c.brown_member_id = $1`, memberID,
	).Scan(&c.ID, &c.MemberID, &c.Code, &c.Name, &c.Phone, &c.Email, &c.Points, &c.IsActive, &tID, &tCode, &tName, &tActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	if tID != nil && tActive != nil && *tActive {
		c.TypeID = tID
		c.Type = &memberType{ID: *tID, Code: *tCode, Name: *tName, IsActive: true}
	}
	rows, err := db.Query(ctx, `
		SELECT card_number, balance::text FROM wallet_cards
		WHERE customer_id = $1::uuid AND status = 'ACTIVE' ORDER BY issued_at ASC`, c.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	total := new(big.Rat)
	for rows.Next() {
		var card, bal string
		if err := rows.Scan(&card, &bal); err != nil {
			return nil, err
		}
		r, ok := new(big.Rat).SetString(bal)
		if !ok {
			r = new(big.Rat)
		}
		total.Add(total, r)
		f, _ := r.Float64()
		last4 := card
		if len(card) > 4 {
			last4 = card[len(card)-4:]
		}
		c.Wallets = append(c.Wallets, wallet{Last4: last4, Balance: f})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	c.WalletBalance = roundCents(total, true)
	c.PointsValue = pointsValue(c.Points, pointValue)
	return c, nil
}
