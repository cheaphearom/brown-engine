// Copyright (c) 2026 Chea Phearom. All rights reserved.
// Proprietary and confidential: see the LICENSE file.

package config

import "testing"

func TestCleanDatabaseURL(t *testing.T) {
	got := CleanDatabaseURL("postgresql://pos:x@postgres:5432/pos?schema=public&connection_limit=5&pool_timeout=10&sslmode=disable")
	if got != "postgresql://pos:x@postgres:5432/pos?sslmode=disable" {
		t.Errorf("got %s", got)
	}
}
