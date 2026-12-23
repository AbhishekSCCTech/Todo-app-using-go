// Package migrations embeds the todo database migrations.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
