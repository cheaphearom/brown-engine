// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

package httpx

import (
	"context"
	"net/http"
)

// Info is filled in while a call is handled and written to the access log at the end.
type Info struct {
	Route string // the call without its ids: GET /brown/orders/:orderNo
	Via   string // who answered: native (brown-engine), brown-api, api, or empty when no one could
}

type infoKey struct{}

// WithInfo starts a call's Info (Via = native until a proxy answers).
func WithInfo(ctx context.Context) (context.Context, *Info) {
	i := &Info{Via: "native"}
	return context.WithValue(ctx, infoKey{}, i), i
}

// InfoFrom returns the call's Info; a throwaway one when there is none (in tests).
func InfoFrom(r *http.Request) *Info {
	if i, ok := r.Context().Value(infoKey{}).(*Info); ok {
		return i
	}
	return &Info{}
}
