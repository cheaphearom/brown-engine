// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.
package main

import (
	"encoding/json"
	"net/http"
	"time"
)

// Errors look exactly like the POS API's (NestJS): {"message":"...","error":"Not Found","statusCode":404}
func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, apiError{Message: message, Error: http.StatusText(status), StatusCode: status})
}

// apiError keeps the POS API's field order: message, error, statusCode.
type apiError struct {
	Message    string `json:"message"`
	Error      string `json:"error"`
	StatusCode int    `json:"statusCode"`
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// isoTime is a time the way the POS API sends it: 2026-12-15T10:09:56.123Z, or null.
type isoTime struct{ t *time.Time }

func (v isoTime) MarshalJSON() ([]byte, error) {
	if v.t == nil {
		return []byte("null"), nil
	}
	return json.Marshal(v.t.UTC().Format("2006-01-02T15:04:05.000Z07:00"))
}
