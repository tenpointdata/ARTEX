package db

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// scratchDatabase points at a database name that does not exist yet on the
// configured server and drops it when the test ends.
func scratchDatabase(t *testing.T) string {
	t.Helper()
	u, err := url.Parse(testDSN(t))
	if err != nil {
		t.Skipf("DSN is not a URL: %v", err)
	}
	name := fmt.Sprintf("artex_scratch_%d_%d", os.Getpid(), time.Now().UnixNano())
	admin := *u
	admin.Path = "/postgres"
	u.Path = "/" + name
	t.Cleanup(func() {
		conn, err := sql.Open("pgx", admin.String())
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = conn.Exec(`DROP DATABASE IF EXISTS ` + pgx.Identifier{name}.Sanitize() + ` WITH (FORCE)`)
	})
	return u.String()
}

// Processes started at once on a fresh DSN all reach CREATE DATABASE; the
// losers of that race must not fail.
func TestEnsureDatabaseConcurrentCreate(t *testing.T) {
	dsn := scratchDatabase(t)
	var wg sync.WaitGroup
	errs := make([]error, 6)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = ensureDatabase(dsn)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("ensureDatabase #%d: %v", i, err)
		}
	}
}

// On a DSN whose database does not exist yet, LockTestSuite still takes the
// lock: a second holder waits until the first releases (card c-d96d2b).
func TestLockTestSuiteOnFreshDatabase(t *testing.T) {
	t.Setenv("ARTEX_PG_DSN", scratchDatabase(t))
	release := LockTestSuite()
	got := make(chan struct{})
	go func() {
		second := LockTestSuite()
		close(got)
		second()
	}()
	select {
	case <-got:
		release()
		t.Fatal("second LockTestSuite returned while the first held the lock")
	case <-time.After(500 * time.Millisecond):
	}
	release()
	select {
	case <-got:
	case <-time.After(10 * time.Second):
		t.Fatal("second LockTestSuite did not get the lock after release")
	}
}
