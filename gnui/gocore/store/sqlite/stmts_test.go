package sqlite

import (
	"context"
	"database/sql/driver"
	"fmt"
	"path/filepath"
	"testing"
)

// raw is one connection of the driver's, below database/sql.
func raw(t *testing.T) *conn {
	t.Helper()
	need(t)
	path := filepath.Join(t.TempDir(), "a.db")
	c, err := NewConnector(Config{Path: path, Key: testKey(1)})
	if err != nil {
		t.Fatal(err)
	}
	dc, err := c.Connect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dc.Close() })
	return dc.(*conn)
}

func mustExec(t *testing.T, cn *conn, q string, args ...driver.Value) {
	t.Helper()
	if _, err := cn.ExecContext(context.Background(), q, named(args)); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func open(t *testing.T, cn *conn, q string, args ...driver.Value) driver.Rows {
	t.Helper()
	r, err := cn.QueryContext(context.Background(), q, named(args))
	if err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return r
}

func next(t *testing.T, r driver.Rows) driver.Value {
	t.Helper()
	dest := make([]driver.Value, len(r.Columns()))
	if err := r.Next(dest); err != nil {
		t.Fatal(err)
	}
	return dest[0]
}

// The same SQL runs on the statement prepared for it before, with only the
// new values; while its rows are open, it runs on another.
func TestAStatementIsKeptPrepared(t *testing.T) {
	cn := raw(t)
	mustExec(t, cn, "CREATE TABLE t(a INTEGER, b TEXT)")
	const insert, query = "INSERT INTO t VALUES(?,?)", "SELECT b FROM t WHERE a=?"
	for i := range 3 {
		mustExec(t, cn, insert, int64(i), fmt.Sprint("b", i))
	}
	s := cn.stmts[insert]
	if s == nil || s.busy {
		t.Fatal("the insert was not kept")
	}
	outer := open(t, cn, query, int64(0))
	if v := next(t, outer); v != "b0" {
		t.Fatalf("outer row %v", v)
	}
	inner := open(t, cn, query, int64(1))
	if v := next(t, inner); v != "b1" {
		t.Errorf("inner row %v", v)
	}
	inner.Close()
	outer.Close()
	again := open(t, cn, query, nil)
	if err := again.Next(make([]driver.Value, 1)); err == nil {
		t.Error("the value bound before was still bound")
	}
	again.Close()
	if cn.stmts[query] == nil || cn.stmts[query].busy || cn.stmts[insert] != s {
		t.Error("the statements were not given back")
	}
}

// An open read ends with its rows: a kept statement must not pin the WAL's
// snapshot, nor fail a schema change.
func TestAKeptStatementHoldsNothing(t *testing.T) {
	cn := raw(t)
	mustExec(t, cn, "PRAGMA journal_mode = WAL")
	mustExec(t, cn, "CREATE TABLE t(a INTEGER)")
	for i := range 100 {
		mustExec(t, cn, "INSERT INTO t VALUES(?)", int64(i))
	}
	r := open(t, cn, "SELECT * FROM t ORDER BY a")
	next(t, r) // and not to its end
	r.Close()
	// Fails with SQLITE_LOCKED while a statement of this connection reads.
	mustExec(t, cn, "PRAGMA wal_checkpoint(TRUNCATE)")
	mustExec(t, cn, "ALTER TABLE t ADD COLUMN b TEXT DEFAULT 'new'")
	r = open(t, cn, "SELECT * FROM t ORDER BY a")
	if got := r.Columns(); len(got) != 2 || got[1] != "b" {
		t.Errorf("columns after the change: %v", got)
	}
	r.Close()
	mustExec(t, cn, "DROP TABLE t")
}

// The statements kept are bounded, a failed one is prepared anew, and
// closing the connection finalizes them all, one with open rows too.
func TestStatementsAreBoundedAndFinalized(t *testing.T) {
	cn := raw(t)
	mustExec(t, cn, "CREATE TABLE t(a INTEGER PRIMARY KEY)")
	for i := range 3 * maxStmts {
		mustExec(t, cn, fmt.Sprintf("INSERT INTO t VALUES(%d)", i))
	}
	if n := len(cn.stmts); n > maxStmts {
		t.Errorf("%d statements kept, want at most %d", n, maxStmts)
	}
	const insert = "INSERT INTO t VALUES(?)"
	if _, err := cn.ExecContext(context.Background(), insert, named([]driver.Value{int64(1)})); err == nil {
		t.Fatal("a second row 1 was accepted")
	}
	if cn.stmts[insert] != nil {
		t.Error("a statement that failed was kept")
	}
	mustExec(t, cn, insert, int64(10_000))
	r := open(t, cn, "SELECT a FROM t")
	next(t, r)
	if err := cn.Close(); err != nil {
		t.Fatal(err)
	}
	if err := r.Next(make([]driver.Value, 1)); err != driver.ErrBadConn {
		t.Errorf("a row after the close: %v", err)
	}
	r.Close()
}
