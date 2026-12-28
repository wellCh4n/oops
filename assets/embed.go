package assets

import "embed"

// FS holds embedded static assets (default IDE config and skill CLI script).
//
//go:embed ide-default-config.json skill/oops.py
var FS embed.FS
