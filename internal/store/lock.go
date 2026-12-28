package store

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/port"
)

var _ port.NamedLockRegistry = (*MysqlNamedLockRegistry)(nil)

// MysqlNamedLockRegistry owns one session independently of the query pool.
// Repeated local acquisitions must not increment MySQL's recursive lock count.
type MysqlNamedLockRegistry struct {
	mu     sync.Mutex
	db     *sql.DB
	conn   *sql.Conn
	held   map[string]bool
	done   chan struct{}
	failed bool
}

func NewMysqlNamedLockRegistry(cfg *config.Config) (*MysqlNamedLockRegistry, error) {
	db, err := openDB(cfg, false)
	if err != nil {
		return nil, err
	}
	return newRegistry(db), nil
}

func newRegistry(db *sql.DB) *MysqlNamedLockRegistry {
	db.SetMaxOpenConns(1)
	// Conn.Close must actually end the session and release all its locks.
	db.SetMaxIdleConns(0)
	r := &MysqlNamedLockRegistry{db: db, held: make(map[string]bool), done: make(chan struct{})}
	go r.keepAlive()
	return r
}

func (r *MysqlNamedLockRegistry) TryAcquire(ctx context.Context, name string) bool {
	if strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > 64 {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.db == nil || ctx.Err() != nil {
		return false
	}
	if r.held[name] {
		return true
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if r.conn == nil {
		conn, err := r.db.Conn(ctx)
		if err != nil {
			r.lost(err)
			return false
		}
		r.conn = conn
	}
	var result sql.NullInt64
	if err := r.conn.QueryRowContext(ctx, "SELECT GET_LOCK(?, 0)", name).Scan(&result); err != nil {
		r.lost(err)
		return false
	}
	if r.failed {
		slog.Info("MySQL lock session restored")
		r.failed = false
	}
	if result.Valid && result.Int64 == 1 {
		r.held[name] = true
		return true
	}
	return false
}

func (r *MysqlNamedLockRegistry) IsHeld(name string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.held[name]
}

func (r *MysqlNamedLockRegistry) HeldLocks() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Sorted(maps.Keys(r.held))
}

func (r *MysqlNamedLockRegistry) Release(ctx context.Context, name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.held[name] {
		return
	}
	delete(r.held, name)
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var result sql.NullInt64
	if err := r.conn.QueryRowContext(ctx, "SELECT RELEASE_LOCK(?)", name).Scan(&result); err != nil {
		r.lost(err)
	}
}

func (r *MysqlNamedLockRegistry) keepAlive() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.done:
			return
		case <-ticker.C:
			r.validate()
		}
	}
}

func (r *MysqlNamedLockRegistry) validate() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.conn == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := r.conn.PingContext(ctx); err != nil {
		r.lost(err)
	}
}

func (r *MysqlNamedLockRegistry) lost(err error) {
	if !r.failed {
		slog.Warn("MySQL lock session unavailable", "locks", len(r.held), "error", err)
		r.failed = true
	}
	r.disconnect()
}

func (r *MysqlNamedLockRegistry) disconnect() error {
	clear(r.held)
	if r.conn == nil {
		return nil
	}
	err := r.conn.Close()
	r.conn = nil
	if errors.Is(err, sql.ErrConnDone) {
		return nil
	}
	return err
}

func (r *MysqlNamedLockRegistry) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.db == nil {
		return nil
	}
	close(r.done)
	err := errors.Join(r.disconnect(), r.db.Close())
	r.db = nil
	return err
}
