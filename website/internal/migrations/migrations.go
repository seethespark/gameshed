// Package migrations holds Game Shed's migrations, applied in order by db.Migrate. A released
// file is never edited: a change is a new file. Its data design is approved by a person first.
package migrations

import (
	"embed"

	"gameshed/internal/db"
)

//go:embed *.sql
var files embed.FS

// GameShed is the stream of migrations, with its version table.
var GameShed = db.Stream{Name: "gameshed", FS: files, Table: "schema_version"}
