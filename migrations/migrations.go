// Package migrations embeds the SQL migrations, so they are found whatever
// folder the program or a test runs from.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
