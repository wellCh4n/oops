package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

// Use a real sql.Conn over a scripted driver so the tests exercise session
// disposal and reconnect without a server or a 30-second timer.
type lockConnector struct {
	opens, closes, gets, releases int
	failOpen, failQuery, failPing bool
	result                        driver.Value
}

func (d *lockConnector) Driver() driver.Driver { return nil }
func (d *lockConnector) Connect(context.Context) (driver.Conn, error) {
	d.opens++
	if d.failOpen {
		return nil, errors.New("offline")
	}
	return &lockSession{d}, nil
}

type lockSession struct{ d *lockConnector }

func (s *lockSession) Close() error { s.d.closes++; return nil }
func (*lockSession) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected prepare")
}
func (*lockSession) Begin() (driver.Tx, error) { return nil, errors.New("unexpected transaction") }
func (s *lockSession) Ping(context.Context) error {
	if s.d.failPing {
		return errors.New("connection lost")
	}
	return nil
}
func (s *lockSession) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if len(args) != 1 {
		return nil, errors.New("expected one lock name")
	}
	switch query {
	case "SELECT GET_LOCK(?, 0)":
		s.d.gets++
	case "SELECT RELEASE_LOCK(?)":
		s.d.releases++
	default:
		return nil, errors.New("unexpected query")
	}
	if s.d.failQuery {
		return nil, errors.New("query failed")
	}
	return &lockResult{value: s.d.result}, nil
}

type lockResult struct {
	value driver.Value
	read  bool
}

func (*lockResult) Columns() []string { return []string{"result"} }
func (*lockResult) Close() error      { return nil }
func (r *lockResult) Next(dest []driver.Value) error {
	if r.read {
		return io.EOF
	}
	r.read = true
	dest[0] = r.value
	return nil
}

func TestNamedLockSession(t *testing.T) {
	ctx := t.Context()
	d := &lockConnector{result: int64(1)}
	r := newRegistry(sql.OpenDB(d))
	defer r.Close()
	r.Release(ctx, "missing")
	r.validate()
	require.False(t, r.TryAcquire(ctx, " "))
	require.False(t, r.TryAcquire(ctx, strings.Repeat("a", 65)))
	require.Zero(t, d.opens)
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			if !r.TryAcquire(ctx, "job") {
				t.Error("failed concurrent acquire")
			}
		})
	}
	wg.Wait()
	require.Equal(t, 1, d.gets)
	require.Equal(t, 1, d.opens)
	snapshot := r.HeldLocks()
	require.True(t, r.TryAcquire(ctx, "pipeline"))
	require.Equal(t, []string{"job"}, snapshot)
	r.Release(ctx, "job")
	r.Release(ctx, "job")
	require.Equal(t, 1, d.releases)
	require.False(t, r.IsHeld("job"))
	require.True(t, r.IsHeld("pipeline"))
	require.NoError(t, r.Close())
	require.Empty(t, r.HeldLocks())
	require.Equal(t, 1, d.closes)
	require.False(t, r.TryAcquire(ctx, "pipeline"))
}

func TestNamedLockFailureRecovery(t *testing.T) {
	ctx := t.Context()
	d := &lockConnector{failOpen: true}
	r := newRegistry(sql.OpenDB(d))
	defer r.Close()
	require.False(t, r.TryAcquire(ctx, "a"))
	d.failOpen = false
	for _, result := range []driver.Value{nil, int64(0)} {
		d.result = result
		require.False(t, r.TryAcquire(ctx, "a"))
		require.Empty(t, r.HeldLocks())
	}
	d.result = int64(1)
	require.True(t, r.TryAcquire(ctx, "a"))
	require.True(t, r.TryAcquire(ctx, "b"))
	d.failPing = true
	r.validate()
	require.Empty(t, r.HeldLocks())
	require.Equal(t, 1, d.closes)
	d.failPing = false
	require.True(t, r.TryAcquire(ctx, "a"))
	require.Equal(t, 3, d.opens)
	d.failQuery = true
	require.False(t, r.TryAcquire(ctx, "b"))
	require.Empty(t, r.HeldLocks())
	d.failQuery = false
	require.True(t, r.TryAcquire(ctx, "a"))
	require.True(t, r.TryAcquire(ctx, "b"))
	d.failQuery = true
	r.Release(ctx, "a")
	require.Empty(t, r.HeldLocks())
	require.Equal(t, 3, d.closes)
}
