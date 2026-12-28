package port

import "context"

// NamedLockRegistry coordinates scheduled jobs across multiple backend instances
// using MySQL user-level session locks (GET_LOCK / RELEASE_LOCK) on one dedicated connection.
type NamedLockRegistry interface {
	TryAcquire(ctx context.Context, name string) bool
	IsHeld(name string) bool
	HeldLocks() []string
	Release(ctx context.Context, name string)
	Close() error
}
