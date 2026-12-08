//go:build !windows

package crypto

import "os"

func createPrivateKeyFile(dir string) (*os.File, error) {
	return os.CreateTemp(dir, ".master.key.*.tmp")
}

func createExclusivePrivateKeyFile(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
}
