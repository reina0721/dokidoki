//go:build !windows

package crypto

import "os"

func createPrivateKeyFile(dir string) (*os.File, error) {
	return os.CreateTemp(dir, ".master.key.*.tmp")
}
