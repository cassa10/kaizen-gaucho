// Package migrations embebe las migraciones SQL de goose para que el CLI kaizen las lleve en el binario.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
