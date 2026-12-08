//go:build !windows

package testcheckout

import (
	"os"
	"testing"
)

// PrivateDir creates a test-owned temporary directory with 0700 permissions.
func PrivateDir(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal("could not isolate fixture directory")
	}
	return dir
}
