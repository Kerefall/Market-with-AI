// Package migrations встраивает SQL-миграции в бинарник API.
// Файлы *.down.sql в автоматический прогон не попадают: они для ручного отката.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
