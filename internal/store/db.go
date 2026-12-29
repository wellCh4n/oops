// Package store implements the repository ports with MySQL.
package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/crypto"
	"github.com/wellch4n/oops/internal/domain"
)

// Open returns the application pool. Migrations and named locks use separate sessions.
func Open(ctx context.Context, cfg *config.Config) (*sql.DB, error) {
	db, err := openDB(cfg, false)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(cfg.Database.MaxOpenConns)
	db.SetMaxIdleConns(cfg.Database.MaxIdleConns)
	db.SetConnMaxLifetime(cfg.ConnMaxLifetimeDuration())
	if err = db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func openDB(cfg *config.Config, multi bool) (*sql.DB, error) {
	mc, err := cfg.MySQLConfig()
	if err != nil {
		return nil, err
	}
	mc.MultiStatements = multi
	connector, err := mysql.NewConnector(mc)
	if err != nil {
		return nil, err
	}
	return sql.OpenDB(connector), nil
}

type dbtx interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func transaction(ctx context.Context, db *sql.DB, work func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = work(tx); err != nil {
		return err
	}
	return tx.Commit()
}

type row interface{ Scan(...any) error }

func one[T any](ctx context.Context, q dbtx, scan func(row) (*T, error), query string, args ...any) (*T, error) {
	item, err := scan(q.QueryRowContext(ctx, query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return item, nil
}

func many[T any](ctx context.Context, q dbtx, scan func(row) (T, error), query string, args ...any) ([]T, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]T, 0)
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func pageOf[T any](ctx context.Context, q dbtx, scan func(row) (T, error), columns, from, order string, args, orderArgs []any, page, size int) (domain.PageResult[T], error) {
	var empty domain.PageResult[T]
	if size <= 0 {
		return empty, errors.New("page size must be positive")
	}
	var total int64
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) "+from, args...).Scan(&total); err != nil {
		return empty, err
	}
	page = max(page, 1)
	if total == 0 || int64(page-1) > (total-1)/int64(size) {
		return domain.NewPageResult[T](nil, total, size), nil
	}
	args = append(args, orderArgs...)
	args = append(args, size, (page-1)*size)
	items, err := many(ctx, q, scan, "SELECT "+columns+" "+from+" ORDER BY "+order+" LIMIT ? OFFSET ?", args...)
	if err != nil {
		return empty, err
	}
	return domain.NewPageResult(items, total, size), nil
}

func exists(ctx context.Context, q dbtx, query string, args ...any) (bool, error) {
	var found bool
	err := q.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM "+query+")", args...).Scan(&found)
	return found, err
}

func placeholders(n int) string {
	if n == 0 {
		return "NULL"
	}
	return strings.Repeat("?,", n-1) + "?"
}

func values[T ~string](items []T) []any {
	out := make([]any, len(items))
	for i, v := range items {
		out[i] = v
	}
	return out
}

// saveRow merges by primary key only. ON DUPLICATE KEY UPDATE would overwrite
// another entity on a conflicting host, application name or access token.
// Table and column names are constants supplied by the repositories.
func saveRow(ctx context.Context, q dbtx, table string, id *string, created *time.Time, columns string, args ...any) error {
	if *id != "" {
		assigns := strings.ReplaceAll(columns, ",", "=?,") + "=?"
		res, err := q.ExecContext(ctx, "UPDATE "+table+" SET "+assigns+" WHERE id=?", append(args, *id)...)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		// MySQL reports zero for both an unchanged row and a missing one.
		if created != nil && created.IsZero() {
			err = q.QueryRowContext(ctx, "SELECT created_time FROM "+table+" WHERE id=?", *id).Scan(nullable(created))
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		} else if n != 0 {
			return nil
		} else if found, err := exists(ctx, q, table+" WHERE id=?", *id); err != nil || found {
			return err
		}
	}
	return insertRow(ctx, q, table, id, created, columns, args...)
}

func insertRow(ctx context.Context, q dbtx, table string, id *string, created *time.Time, columns string, args ...any) error {
	if *id == "" {
		*id = crypto.NewNanoID()
	}
	if created != nil {
		if created.IsZero() {
			*created = time.Now()
		}
		columns += ",created_time"
		args = append(args, *created)
	}
	args = append(args, *id)
	_, err := q.ExecContext(ctx, "INSERT INTO "+table+" ("+columns+",id) VALUES ("+placeholders(len(args))+")", args...)
	return err
}
