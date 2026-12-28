package store

import (
	"context"
	"sync"

	"github.com/pressly/goose/v3"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/migrations"
)

// Goose's package-level dialect and filesystem are shared between callers.
var migrationMu sync.Mutex

func Migrate(ctx context.Context, cfg *config.Config) error {
	migrationMu.Lock()
	defer migrationMu.Unlock()
	migrateDB, err := openDB(cfg, true)
	if err != nil {
		return err
	}
	defer migrateDB.Close()
	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("mysql"); err != nil {
		return err
	}
	return goose.UpContext(ctx, migrateDB, ".")
}
