package migrations

import "gameshed/internal/db"

// Tables lists every table, which decides what each database role may do with it. A test holds
// it to the database, so a new table can't be forgotten.
var Tables = []db.Table{
	{Name: "schema_version", Class: db.Internal},
	{Name: "setting", Class: db.Reference, Secrets: []string{"value_encrypted"}},
}
