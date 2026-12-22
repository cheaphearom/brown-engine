// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.
// Package proxy passes BROWN calls on to the POS API: brown-api, or api when brown-api cannot be reached.
package proxy

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/cheaphearom/brown-engine/internal/httpx"
)

// Forwarder passes a BROWN call on to the POS API (brown-api), unchanged. If brown-api cannot be reached at all
// (not running, restarting), the same call goes to api instead. Nothing was sent in that case, so it is safe to
// send it again; once brown-api has received a call, its answer (or timeout) is final.
type Forwarder struct {
	primary, fallback string
	client            *http.Client
}

var hopHeaders = map[string]bool{
	"Connection": true, "Keep-Alive": true, "Proxy-Authenticate": true, "Proxy-Authorization": true,
	"Te": true, "Trailer": true, "Transfer-Encoding": true, "Upgrade": true,
}

// New: primary is brown-api, fallback is api (empty = none).
func New(primary, fallback string, timeout time.Duration) *Forwarder {
	tr := &http.Transport{
		Proxy:               nil,
		DialContext:         newRoundRobin(&net.Dialer{Timeout: 3 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		MaxIdleConns:        200,
		MaxIdleConnsPerHost: 100,
		IdleConnTimeout:     90 * time.Second,
	}
	return &Forwarder{primary: primary, fallback: fallback, client: &http.Client{Transport: tr, Timeout: timeout}}
}

// roundRobin opens each new connection to the next address of a name. With several brown-api copies, the name
// "brown-api" has one address per copy; a plain dial would almost always take the first one, so one copy would get
// nearly every call. An address that refuses is skipped (a copy restarting).
type roundRobin struct {
	dialer *net.Dialer
	lookup func(ctx context.Context, host string) ([]string, error)
	next   atomic.Uint64
}

func newRoundRobin(d *net.Dialer) *roundRobin {
	return &roundRobin{dialer: d, lookup: net.DefaultResolver.LookupHost}
}

func (r *roundRobin) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || net.ParseIP(host) != nil {
		return r.dialer.DialContext(ctx, network, addr)
	}
	ips, err := r.lookup(ctx, host)
	if err != nil || len(ips) < 2 {
		return r.dialer.DialContext(ctx, network, addr)
	}
	sort.Strings(ips) // same order every time, so the turn moves fairly
	start := int(r.next.Add(1)-1) % len(ips)
	var last error
	for i := range ips {
		conn, err := r.dialer.DialContext(ctx, network, net.JoinHostPort(ips[(start+i)%len(ips)], port))
		if err == nil {
			return conn, nil
		}
		last = err
	}
	return nil, last
}

// couldNotConnect: the request never reached the server, so sending it elsewhere cannot do it twice.
func couldNotConnect(err error) bool {
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" {
		return true
	}
	var dns *net.DNSError
	return errors.As(err, &dns) || errors.Is(err, syscall.ECONNREFUSED)
}

// ServeHTTP passes the call on and notes in the access log who answered ("brown-api", "api" or "").
func (f *Forwarder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	httpx.InfoFrom(r).Via = f.forward(w, r)
}

func (f *Forwarder) forward(w http.ResponseWriter, r *http.Request) string {
	body, err := io.ReadAll(r.Body) // already read and limited by middleware.BodyLimit
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "Could not read the request")
		return ""
	}
	resp, err := f.send(r.Context(), f.primary, r, body)
	used := "brown-api"
	if err != nil && f.fallback != "" && couldNotConnect(err) {
		resp, err = f.send(r.Context(), f.fallback, r, body)
		used = "api"
	}
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "Client.Timeout") {
			httpx.WriteError(w, http.StatusGatewayTimeout, "The POS API did not answer in time. Try again; sending the same order again is safe.")
		} else {
			httpx.WriteError(w, http.StatusBadGateway, "The POS API could not be reached. Try again shortly.")
		}
		return ""
	}
	defer resp.Body.Close()
	for k, vs := range resp.Header {
		if hopHeaders[k] {
			continue
		}
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
	return used
}

func (f *Forwarder) send(ctx context.Context, base string, r *http.Request, body []byte) (*http.Response, error) {
	out, err := http.NewRequestWithContext(ctx, r.Method, base+r.URL.RequestURI(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	for k, vs := range r.Header {
		if hopHeaders[k] || k == "Host" {
			continue
		}
		for _, v := range vs {
			out.Header.Add(k, v)
		}
	}
	client := clientIP(r)
	if prior := r.Header.Get("X-Forwarded-For"); prior != "" {
		out.Header.Set("X-Forwarded-For", prior+", "+client)
	} else {
		out.Header.Set("X-Forwarded-For", client)
	}
	if r.Header.Get("X-Forwarded-Proto") == "" {
		out.Header.Set("X-Forwarded-Proto", "http")
	}
	out.Header.Set("X-Forwarded-Host", r.Host)
	out.Header.Set("X-Forwarded-By", "brown-engine")
	return f.client.Do(out)
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
