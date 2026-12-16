// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

package proxy

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/cheaphearom/brown-engine/internal/httpx"
)

func upstream(name string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Upstream", name)
		w.WriteHeader(201)
		_, _ = w.Write([]byte(r.Method + " " + r.URL.RequestURI() + " " + string(b) + " " + r.Header.Get("X-Forwarded-By")))
	}))
}

func closedURL(t *testing.T) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	u := "http://" + l.Addr().String()
	l.Close()
	return u
}

func send(f *Forwarder) (*httptest.ResponseRecorder, string) {
	r := httptest.NewRequest("POST", "/api/v1/brown/orders?x=1", strings.NewReader(`{"a":1}`))
	ctx, info := httpx.WithInfo(r.Context())
	w := httptest.NewRecorder()
	f.ServeHTTP(w, r.WithContext(ctx))
	return w, info.Via
}

func TestForwardToBrownAPI(t *testing.T) {
	brownAPI, api := upstream("brown-api"), upstream("api")
	defer brownAPI.Close()
	defer api.Close()
	w, via := send(New(brownAPI.URL, api.URL, 5*time.Second))
	if w.Code != 201 || via != "brown-api" || w.Header().Get("X-Upstream") != "brown-api" {
		t.Fatalf("got %d via %q", w.Code, via)
	}
	if w.Body.String() != `POST /api/v1/brown/orders?x=1 {"a":1} brown-engine` {
		t.Fatalf("passed on unchanged: %s", w.Body)
	}
}

func TestFallbackWhenBrownAPIIsDown(t *testing.T) {
	api := upstream("api")
	defer api.Close()
	w, via := send(New(closedURL(t), api.URL, 5*time.Second))
	if w.Code != 201 || via != "api" {
		t.Fatalf("got %d via %q", w.Code, via)
	}
}

func TestBothDown(t *testing.T) {
	w, via := send(New(closedURL(t), closedURL(t), 5*time.Second))
	if w.Code != http.StatusBadGateway || via != "" {
		t.Fatalf("got %d via %q", w.Code, via)
	}
}

func TestNoFallbackAfterTimeout(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(300 * time.Millisecond) }))
	defer slow.Close()
	api := upstream("api")
	defer api.Close()
	w, via := send(New(slow.URL, api.URL, 100*time.Millisecond))
	if w.Code != http.StatusGatewayTimeout || via != "" {
		t.Fatalf("a call brown-api received is never sent again: got %d via %q", w.Code, via)
	}
}
