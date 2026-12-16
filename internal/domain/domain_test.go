// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

package domain

import (
	"math/big"
	"testing"
	"time"
)

func TestBrownStatus(t *testing.T) {
	cases := []struct{ sale, kitchen, want string }{
		{"COMPLETED", "NEW", "received"},
		{"COMPLETED", "NONE", "received"},
		{"COMPLETED", "PREPARING", "preparing"},
		{"COMPLETED", "READY", "ready"},
		{"COMPLETED", "COMPLETED", "collected"},
		{"COMPLETED", "CANCELLED", "cancelled"},
		{"VOIDED", "NEW", "cancelled"},
		{"REFUNDED", "COMPLETED", "refunded"},
	}
	for _, c := range cases {
		if got := BrownStatus(c.sale, c.kitchen); got != c.want {
			t.Errorf("BrownStatus(%s, %s) = %s, want %s", c.sale, c.kitchen, got, c.want)
		}
	}
}

func TestPointsValueRoundsDown(t *testing.T) {
	v := big.NewRat(1, 100) // 0.01
	for points, want := range map[int64]float64{0: 0, 120: 1.2, 999: 9.99, 1: 0.01} {
		if got := (&Member{Points: points}).PointsValue(v); got != want {
			t.Errorf("PointsValue(%d) = %v, want %v", points, got, want)
		}
	}
	if got := (&Member{Points: 7}).PointsValue(big.NewRat(15, 1000)); got != 0.1 { // 0.105 → 0.10
		t.Errorf("PointsValue rounds down: got %v", got)
	}
}

func TestRoundCentsNearest(t *testing.T) {
	r, _ := new(big.Rat).SetString("15.505")
	if got := RoundCents(r, true); got != 15.51 {
		t.Errorf("got %v", got)
	}
}

func TestWalletBalanceAndLast4(t *testing.T) {
	a, _ := new(big.Rat).SetString("10.125")
	b, _ := new(big.Rat).SetString("5.5")
	m := &Member{Wallets: []WalletCard{{CardNumber: "WC000123", Balance: a}, {CardNumber: "12", Balance: b}}}
	if got := m.WalletBalance(); got != 15.63 {
		t.Errorf("WalletBalance = %v", got)
	}
	if m.Wallets[0].Last4() != "0123" || m.Wallets[1].Last4() != "12" {
		t.Error("Last4")
	}
}

func TestActiveType(t *testing.T) {
	if (&Member{Type: &MemberType{Code: "STAFF"}}).ActiveType() != nil {
		t.Error("a switched-off type counts as none")
	}
	if (&Member{Type: &MemberType{Code: "STAFF", IsActive: true}}).ActiveType() == nil {
		t.Error("an active type is kept")
	}
}

func TestKeyRules(t *testing.T) {
	store := "s1"
	past := time.Now().Add(-time.Hour)
	k := &APIKey{ID: "k", Scopes: []string{ScopeBrownOrders}, StoreID: &store}
	if !k.Usable(time.Now()) || !k.HasScope(ScopeBrownOrders) || !k.CanAccessStore("s1") || k.CanAccessStore("s2") {
		t.Fatal("basic key rules")
	}
	if (&APIKey{Revoked: true}).Usable(time.Now()) || (&APIKey{ExpiresAt: &past}).Usable(time.Now()) {
		t.Fatal("revoked or expired keys are not usable")
	}
	if !(&APIKey{Scopes: []string{"*"}}).HasScope(ScopeBrownOrders) {
		t.Fatal("* allows everything")
	}
}

func TestIDRules(t *testing.T) {
	if !ValidMemberID("B-1_x") || ValidMemberID("a b") || ValidMemberID("") {
		t.Error("member ids")
	}
	if !ValidOrderNo("TEST-1001") || ValidOrderNo("-x") || ValidOrderNo("a/b") {
		t.Error("order numbers")
	}
}
