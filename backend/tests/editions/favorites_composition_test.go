package editions_test

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// This fixture composes the actual production SQLite pool and repository.
// Keep the integration out of the business leaf's own test dependency graph.
func TestSQLiteFavoritesRepositoryComposition(t *testing.T) {
	const fixture = "./tests/editions/testdata/favorites-sqlite"
	output := goCommand(t, filepath.Join("..", ".."), "", "test", "-mod=readonly", "-count=1", "-json", fixture)
	want := map[string]bool{
		"TestSQLiteFavoritesProjectsLegacyPresenceAndOrderedEditors": false,
		"TestSQLiteFavoritesTransactionAndSequence":                  false,
	}
	d := json.NewDecoder(strings.NewReader(output))
	for d.More() {
		var e struct{ Action, Test string }
		if err := d.Decode(&e); err != nil {
			t.Fatal(err)
		}
		if e.Action == "skip" {
			t.Fatal("skipped composition case", e.Test)
		}
		if e.Action == "pass" && e.Test != "" {
			want[e.Test] = true
		}
	}
	for name, passed := range want {
		if !passed {
			t.Error("missing composition case", name)
		}
	}
}
