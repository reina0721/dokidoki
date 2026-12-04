package policy

import (
	"path/filepath"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

func JournalPath(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || filepath.Dir(path) == path {
		return &config.FieldError{Field: "AUDIT_JOURNAL_PATH"}
	}
	return nil
}
func Capacity(limit string) (int, error) {
	if limit == "" {
		return 10000, nil
	}
	n, err := strconv.Atoi(limit)
	if err != nil || n <= 0 || n > 1000000 {
		return 0, &config.FieldError{Field: "AUDIT_JOURNAL_CAPACITY"}
	}
	return n, nil
}
