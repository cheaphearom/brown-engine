// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

package service

import (
	"context"
	"errors"
	"math/big"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cheaphearom/brown-engine/internal/domain"
)

type fakeKeys struct {
	keys    map[string]*domain.APIKey
	finds   atomic.Int32
	touched chan string
	fail    error
}

func (f *fakeKeys) FindByHash(_ context.Context, h string) (*domain.APIKey, error) {
	f.finds.Add(1)
	if f.fail != nil {
		return nil, f.fail
	}
	if k, ok := f.keys[h]; ok {
		return k, nil
	}
	return nil, domain.ErrNotFound
}

func (f *fakeKeys) TouchLastUsed(_ context.Context, id string) error { f.touched <- id; return nil }

func TestAuthCachesKeysAndMisses(t *testing.T) {
	repo := &fakeKeys{keys: map[string]*domain.APIKey{HashKey("pos_good"): {ID: "k1"}}, touched: make(chan string, 4)}
	now := time.Unix(1_800_000_000, 0)
	a := NewAuth(repo, 30*time.Second)
	a.now = func() time.Time { return now }
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		if k, err := a.Lookup(ctx, "pos_good"); err != nil || k == nil || k.ID != "k1" {
			t.Fatalf("lookup: %v %v", k, err)
		}
	}
	if repo.finds.Load() != 1 {
		t.Fatalf("a cached key is read once, got %d reads", repo.finds.Load())
	}
	if k, err := a.Lookup(ctx, "pos_wrong"); k != nil || err != nil {
		t.Fatal("a wrong key is nil, not an error")
	}
	a.Lookup(ctx, "pos_wrong")
	if repo.finds.Load() != 2 {
		t.Fatal("a wrong key is remembered too")
	}
	now = now.Add(31 * time.Second)
	a.Lookup(ctx, "pos_good")
	if repo.finds.Load() != 3 {
		t.Fatal("the cache expires")
	}
}

func TestAuthDatabaseError(t *testing.T) {
	a := NewAuth(&fakeKeys{fail: errors.New("down")}, time.Second)
	if _, err := a.Lookup(context.Background(), "x"); err == nil {
		t.Fatal("a database error is returned")
	}
}

func TestAuthTouchAtMostOnceAMinute(t *testing.T) {
	repo := &fakeKeys{touched: make(chan string, 4)}
	now := time.Unix(1_800_000_000, 0)
	a := NewAuth(repo, time.Second)
	a.now = func() time.Time { return now }
	a.Touch("k1")
	a.Touch("k1")
	now = now.Add(61 * time.Second)
	a.Touch("k1")
	for i := 0; i < 2; i++ {
		select {
		case <-repo.touched:
		case <-time.After(time.Second):
			t.Fatal("expected two touches")
		}
	}
	select {
	case <-repo.touched:
		t.Fatal("touched more than once in a minute")
	case <-time.After(50 * time.Millisecond):
	}
}

type fakeMembers map[string]*domain.Member

func (f fakeMembers) FindByBrownID(_ context.Context, id string) (*domain.Member, error) {
	if m, ok := f[id]; ok {
		return m, nil
	}
	return nil, domain.ErrNotFound
}

func TestMembersGet(t *testing.T) {
	s := NewMembers(fakeMembers{"B1": {ID: "c1", Points: 5}}, big.NewRat(1, 100))
	if m, err := s.Get(context.Background(), "B1"); err != nil || m.ID != "c1" {
		t.Fatalf("found: %v %v", m, err)
	}
	if _, err := s.Get(context.Background(), "B2"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("unknown member: ErrNotFound")
	}
	if _, err := s.Get(context.Background(), "bad id"); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("bad id: ErrInvalid")
	}
}

type fakeOrders map[string]*domain.Order

func (f fakeOrders) FindByOrderNo(_ context.Context, no string) (*domain.Order, error) {
	if o, ok := f[no]; ok {
		return o, nil
	}
	return nil, domain.ErrNotFound
}

func TestOrdersGetChecksStore(t *testing.T) {
	s := NewOrders(fakeOrders{"T-1": {OrderNo: "T-1", Store: domain.OrderStore{ID: "s1"}}})
	ctx := context.Background()
	all, s1, s2 := &domain.APIKey{}, "s1", "s2"
	if _, err := s.Get(ctx, all, "T-1"); err != nil {
		t.Fatal("an all-stores key sees every order")
	}
	if _, err := s.Get(ctx, &domain.APIKey{StoreID: &s1}, "T-1"); err != nil {
		t.Fatal("its own store")
	}
	if _, err := s.Get(ctx, &domain.APIKey{StoreID: &s2}, "T-1"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatal("another store: ErrForbidden")
	}
	if _, err := s.Get(ctx, all, "T-2"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("unknown order")
	}
	if _, err := s.Get(ctx, all, "a/b"); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("bad order number")
	}
}
