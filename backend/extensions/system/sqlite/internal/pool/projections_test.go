package pool

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/system/sqlite/api"
)

func TestReadExportDefinitionIsCheckedAfterMigration(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "views.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	items := []api.Setup{{ID: "export", Version: 1, Statements: []string{
		"CREATE TABLE source (public TEXT, private TEXT)",
		"create view IF NOT EXISTS reviewed AS SELECT public FROM source;",
	}}}
	if err := prepare(t.Context(), db, items, true); err != nil {
		t.Fatal(err)
	}
	if err := prepare(t.Context(), db, items, false); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DROP VIEW reviewed"); err != nil {
		t.Fatal(err)
	}
	if err := prepare(t.Context(), db, items, false); err == nil {
		t.Fatal("missing authorized source accepted")
	}
	if _, err := db.Exec("CREATE VIEW reviewed AS SELECT * FROM source"); err != nil {
		t.Fatal(err)
	}
	if err := prepare(t.Context(), db, items, true); err == nil {
		t.Fatal("expanded projection accepted after schema was signed")
	}
}
