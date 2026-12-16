// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

package httpx

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"
)

func TestISOTimeLikeTheAPI(t *testing.T) {
	ts := time.Date(2026, 12, 15, 10, 9, 56, 123_000_000, time.FixedZone("ICT", 7*3600))
	b, _ := json.Marshal(ISOTime{&ts})
	if string(b) != `"2026-12-15T03:09:56.123Z"` {
		t.Errorf("got %s", b)
	}
	b, _ = json.Marshal(ISOTime{})
	if string(b) != "null" {
		t.Errorf("nil time: got %s", b)
	}
}

func TestWriteErrorFieldOrder(t *testing.T) {
	w := httptest.NewRecorder()
	WriteError(w, 404, "No BROWN order X")
	if got := w.Body.String(); got != `{"message":"No BROWN order X","error":"Not Found","statusCode":404}`+"\n" {
		t.Errorf("got %s", got)
	}
}
