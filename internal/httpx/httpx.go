// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

// Package httpx writes JSON answers the way the POS API (NestJS) does.
package httpx

import (
	"encoding/json"
	"net/http"
	"time"
)

// APIError keeps the POS API's field order: message, error, statusCode.
type APIError struct {
	Message    string `json:"message"`
	Error      string `json:"error"`
	StatusCode int    `json:"statusCode"`
}

// WriteError answers like the POS API: {"message":"...","error":"Not Found","statusCode":404}
func WriteError(w http.ResponseWriter, status int, message string) {
	WriteJSON(w, status, APIError{Message: message, Error: http.StatusText(status), StatusCode: status})
}

func WriteJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// ISOTime is a time the way the POS API sends it: 2026-12-15T10:09:56.123Z, or null.
type ISOTime struct{ T *time.Time }

func (v ISOTime) MarshalJSON() ([]byte, error) {
	if v.T == nil {
		return []byte("null"), nil
	}
	return json.Marshal(v.T.UTC().Format("2006-01-02T15:04:05.000Z07:00"))
}
