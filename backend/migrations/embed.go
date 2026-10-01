// Package migrations contains the immutable PostgreSQL and MySQL schema history.
package migrations

import "embed"

//go:embed postgresql/*.sql mysql/*.sql
var Files embed.FS
