// Package migrations holds the database scripts, in order. A script is never edited once applied.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
