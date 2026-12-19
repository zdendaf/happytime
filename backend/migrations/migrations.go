// Package migrations vkládá SQL migrace (goose) do binárky.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
