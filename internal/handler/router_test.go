// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/cheaphearom/brown-engine/internal/domain"
	"github.com/cheaphearom/brown-engine/internal/httpx"
	"github.com/cheaphearom/brown-engine/internal/middleware"
	"github.com/cheaphearom/brown-engine/internal/service"
)

// fakes for the repository layer: the whole chain runs without a database

type keysRepo map[string]*domain.APIKey

func (k keysRepo) FindByHash(_ context.Context, h string) (*domain.APIKey, error) {
	if v, ok := k[h]; ok {
		return v, nil
	}
	return nil, domain.ErrNotFound
}
func (keysRepo) TouchLastUsed(context.Context, string) error { return nil }

type membersRepo struct{}

func (membersRepo) FindByBrownID(_ context.Context, id string) (*domain.Member, error) {
	if id != "B1" {
		return nil, domain.ErrNotFound
	}
	bal, _ := new(big.Rat).SetString("12.5")
	return &domain.Member{ID: "c1", Code: "M0001", Name: "Dara", Points: 250, IsActive: true,
		Type:    &domain.MemberType{ID: "t1", Code: "STAFF", Name: "Staff", IsActive: true},
		Wallets: []domain.WalletCard{{CardNumber: "WC00001234", Balance: bal}}}, nil
}

type ordersRepo struct{}

func (ordersRepo) FindByOrderNo(_ context.Context, no string) (*domain.Order, error) {
	if no != "T-1" {
		return nil, domain.ErrNotFound
	}
	return &domain.Order{OrderNo: no, SaleID: "s", ReceiptNo: "PP01-1", SaleStatus: "COMPLETED", KitchenStatus: "READY",
		Total: 4.5, Store: domain.OrderStore{ID: "store1", Code: "PP01", Name: "Riverside"}, CreatedAt: time.Unix(0, 0)}, nil
}

type pinger struct{ err error }

func (p pinger) Ping(context.Context) error { return p.err }

func newTestRouter(t *testing.T, limit int) (http.Handler, *[]string) {
	t.Helper()
	store1 := "store1"
	keys := keysRepo{
		service.HashKey("pos_good"):   {ID: "k1", Scopes: []string{"brown:orders"}},
		service.HashKey("pos_store1"): {ID: "k2", Scopes: []string{"brown:orders"}, StoreID: &store1},
		service.HashKey("pos_other"):  {ID: "k3", Scopes: []string{"products:read"}},
		service.HashKey("pos_old"):    {ID: "k4", Scopes: []string{"*"}, Revoked: true},
	}
	proxied := &[]string{}
	proxy := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		*proxied = append(*proxied, r.Method+" "+r.URL.Path+" "+string(b))
		httpx.InfoFrom(r).Via = "brown-api"
		w.WriteHeader(299)
	})
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewRouter(Deps{
		Health:       NewHealth(pinger{}),
		Members:      NewMembers(service.NewMembers(membersRepo{}, big.NewRat(1, 100)), log),
		Orders:       NewOrders(service.NewOrders(ordersRepo{}), log),
		Proxy:        proxy,
		Auth:         service.NewAuth(keys, time.Minute),
		Limiter:      middleware.NewLimiter(limit),
		MaxBodyBytes: 1 << 10,
		Log:          log,
	}), proxied
}

func call(h http.Handler, method, path, key, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if key != "" {
		r.Header.Set("X-API-Key", key)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestRouterKeysAndPaths(t *testing.T) {
	h, proxied := newTestRouter(t, 0)
	cases := []struct {
		method, path, key string
		status            int
		message           string
	}{
		{"GET", "/health", "", 200, ""},
		{"GET", "/products", "pos_good", 404, "brown-engine only answers /api/v1/brown/*"},
		{"GET", "/api/v1/brown/../products", "pos_good", 404, "brown-engine only answers /api/v1/brown/*"},
		{"GET", "/api/v1/brown/members/B1", "pos_wrong", 401, "Invalid API key"},
		{"GET", "/api/v1/brown/members/B1", "pos_old", 401, "Invalid API key"},
		{"GET", "/api/v1/brown/members/B1", "pos_other", 403, "API key needs one of the scopes: brown:orders"},
		{"GET", "/api/v1/brown/members/B9", "pos_good", 404, "No POS member for BROWN member B9"},
		{"GET", "/api/v1/brown/members/a.b", "pos_good", 400, "memberId: letters, digits, _ or -, up to 40"},
		{"GET", "/api/v1/brown/orders/T-9", "pos_good", 404, "No BROWN order T-9"},
		{"GET", "/api/v1/brown/orders/T-1", "pos_store1", 200, ""},
	}
	for _, c := range cases {
		w := call(h, c.method, c.path, c.key, "")
		if w.Code != c.status {
			t.Errorf("%s %s (%s): status %d, want %d: %s", c.method, c.path, c.key, w.Code, c.status, w.Body)
			continue
		}
		if c.message != "" {
			var e httpx.APIError
			_ = json.Unmarshal(w.Body.Bytes(), &e)
			if e.Message != c.message || e.StatusCode != c.status {
				t.Errorf("%s %s: message %q, want %q", c.method, c.path, e.Message, c.message)
			}
		}
	}
	if len(*proxied) != 0 {
		t.Errorf("nothing above is passed on, got %v", *proxied)
	}
}

func TestRouterNativeAnswers(t *testing.T) {
	h, _ := newTestRouter(t, 0)
	w := call(h, "GET", "/api/v1/brown/members/B1", "pos_good", "")
	want := `{"id":"c1","memberId":null,"code":"M0001","name":"Dara","phone":null,"email":null,"points":250,"pointsValue":2.5,"walletBalance":12.5,"wallets":[{"last4":"1234","balance":12.5}],"typeId":"t1","type":{"id":"t1","code":"STAFF","name":"Staff","isActive":true},"isActive":true}`
	if strings.TrimSpace(w.Body.String()) != want {
		t.Errorf("member:\n got %s\nwant %s", w.Body, want)
	}
	w = call(h, "GET", "/api/v1/brown/orders/T-1", "pos_good", "")
	var o map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &o)
	if o["status"] != "ready" || o["readyAt"] != nil || o["createdAt"] != "1970-01-01T00:00:00.000Z" {
		t.Errorf("order: %s", w.Body)
	}
}

func TestRouterPassesWritesOn(t *testing.T) {
	h, proxied := newTestRouter(t, 0)
	calls := []struct{ method, path, key, body string }{
		{"POST", "/api/v1/brown/quote", "pos_good", `{"q":1}`},
		{"POST", "/api/v1/brown/orders", "pos_good", `{"o":1}`},
		{"PUT", "/api/v1/brown/members/B1", "pos_good", `{"name":"x"}`},
		{"GET", "/api/v1/brown/orders/T-1/status", "pos_good", ""},
		{"GET", "/api/v1/brown/members/B1", "", ""}, // no key: a staff login, the POS API checks it
	}
	for _, c := range calls {
		if w := call(h, c.method, c.path, c.key, c.body); w.Code != 299 {
			t.Errorf("%s %s: %d, want the proxy's 299", c.method, c.path, w.Code)
		}
	}
	want := []string{
		"POST /api/v1/brown/quote {\"q\":1}", "POST /api/v1/brown/orders {\"o\":1}", "PUT /api/v1/brown/members/B1 {\"name\":\"x\"}",
		"GET /api/v1/brown/orders/T-1/status ", "GET /api/v1/brown/members/B1 ",
	}
	if strings.Join(*proxied, "|") != strings.Join(want, "|") {
		t.Errorf("proxied:\n got %q\nwant %q", *proxied, want)
	}
}

func TestRouterBodyLimit(t *testing.T) {
	h, proxied := newTestRouter(t, 0)
	w := call(h, "POST", "/api/v1/brown/orders", "pos_good", string(bytes.Repeat([]byte("x"), 2048)))
	if w.Code != http.StatusRequestEntityTooLarge || len(*proxied) != 0 {
		t.Fatalf("too large: %d, proxied %v", w.Code, *proxied)
	}
}

func TestRouterRateLimit(t *testing.T) {
	h, _ := newTestRouter(t, 2)
	for i := 0; i < 2; i++ {
		if w := call(h, "GET", "/api/v1/brown/members/B1", "pos_good", ""); w.Code != 200 {
			t.Fatalf("call %d: %d", i, w.Code)
		}
	}
	w := call(h, "GET", "/api/v1/brown/members/B1", "pos_good", "")
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Fatalf("third call: %d, Retry-After %q", w.Code, w.Header().Get("Retry-After"))
	}
	if w := call(h, "GET", "/api/v1/brown/orders/T-1", "pos_good", ""); w.Code != 200 {
		t.Fatal("another route has its own count")
	}
}

func TestHealthDown(t *testing.T) {
	w := httptest.NewRecorder()
	NewHealth(pinger{errors.New("down")}).ServeHTTP(w, httptest.NewRequest("GET", "/health", nil))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d", w.Code)
	}
}
