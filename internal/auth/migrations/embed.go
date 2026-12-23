// Package migrations embeds the auth database migrations.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
