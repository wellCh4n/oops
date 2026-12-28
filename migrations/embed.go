package migrations

import "embed"

// FS holds the embedded SQL database migrations in order.
//
//go:embed *.sql
var FS embed.FS
