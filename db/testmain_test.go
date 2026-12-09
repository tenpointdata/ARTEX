package db

import (
	"os"
	"testing"
)

// TestMain acquires a PostgreSQL advisory lock (7337741002) for the entire
// db test suite. Packages agent and server hold the same lock, so parallel
// `go test ./...` runs serialize across packages on the shared dev DB and
// avoid cross-package cleanup races (e.g. DELETE FROM assets WHERE id > X
// from one package deleting assets created by another).
func TestMain(m *testing.M) {
	// Own database per package (#80): with separate databases, packages stop
	// contending on shared tables and the advisory lock below stops
	// serializing go test ./... across packages.
	SuffixTestDatabase("db")
	box, _ := newSecretBox(testSecretKey)
	activeSecretBox.Store(box)
	// No DB configured: nothing is locked and tests that need PG skip themselves.
	release := LockTestSuite()
	code := m.Run()
	release()
	os.Exit(code)
}
