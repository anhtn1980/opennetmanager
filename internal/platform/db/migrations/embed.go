// Package migrations embeds the SQL migrations of OpenNetManager (SPEC-001
// §4.18). Each card adds its own NNNN_<module>_<slug>.sql file; nothing here
// needs editing when a file is added.
package migrations

import "embed"

// FS holds every migration file of this directory.
//
//go:embed *.sql
var FS embed.FS
