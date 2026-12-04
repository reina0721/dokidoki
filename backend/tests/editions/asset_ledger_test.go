package editions_test

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestSQLiteAssetJournalAndReferences(t *testing.T) {
	sqliteAssetCase(t, "TestGroupCoverCommitsBeforeSigningAndJoinsSlotMutations")
}
func TestSQLiteVerifiedUploadBindsReservationAndObjectVersion(t *testing.T) {
	sqliteAssetCase(t, "TestVerifiedUploadBindsReservationAndObjectVersion")
}
func sqliteAssetCase(t *testing.T, name string) {
	t.Helper()
	output := goCommand(t, filepath.Join("..", ".."), "", "test", "-count=1", "-mod=readonly", "-v", "-run", "^"+name+"$", "./tests/editions/testdata/asset-sqlite")
	if !strings.Contains(output, "--- PASS: "+name+" ") {
		t.Fatal("missing asset composition result", output)
	}
}
