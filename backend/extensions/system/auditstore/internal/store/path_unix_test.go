//go:build unix

package store

import (
	"os"
	"testing"
)

func privateDir(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal("could not isolate fixture directory")
	}
	return dir
}
