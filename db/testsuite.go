package db

import (
	"context"
	"database/sql"
	"log"
)

// testSuiteLockKey is the session advisory lock a package's PG test suite holds
// for its whole run (TestMain), so two `go test` processes on the same test
// database run one after the other instead of racing on shared rows.
const testSuiteLockKey int64 = 7337741002

// LockTestSuite takes the test-suite advisory lock on the database named by the
// resolved DSN (after SuffixTestDatabase) and returns the function that releases
// it. Called from TestMain before m.Run.
//
// The database is created first when it does not exist yet. An advisory lock is
// scoped to one database, so it can only be taken once the database exists;
// pinging a not-yet-created database used to fail and let the suite run without
// the lock. Two processes started on a fresh DSN then raced on shared rows (the
// record_fact refresh tests failed that way, card c-d96d2b).
//
// No configured or reachable database: nothing is locked and release is a no-op;
// PG tests skip or fail on their own.
func LockTestSuite() (release func()) {
	noop := func() {}
	dsn, _, err := DSN()
	if err != nil {
		return noop
	}
	if err := ensureDatabase(dsn); err != nil {
		log.Printf("test suite lock: %v", err)
	}
	pool, err := sql.Open("pgx", dsn)
	if err != nil {
		return noop
	}
	ctx := context.Background()
	conn, err := pool.Conn(ctx)
	if err != nil {
		pool.Close()
		return noop
	}
	if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_lock($1)`, testSuiteLockKey); err != nil {
		log.Printf("test suite lock: %v", err)
		conn.Close()
		pool.Close()
		return noop
	}
	return func() {
		_, _ = conn.ExecContext(ctx, `SELECT pg_advisory_unlock($1)`, testSuiteLockKey)
		conn.Close()
		pool.Close()
	}
}
