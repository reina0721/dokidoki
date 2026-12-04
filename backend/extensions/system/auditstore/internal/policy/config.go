package policy

import (
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

func Name(s string) bool {
	if len(s) == 0 || len(s) > 63 {
		return false
	}
	return strings.IndexFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' || r == '.')
	}) == -1
}
func Days(raw string) (int, error) {
	days, err := strconv.Atoi(raw)
	if err != nil || days < 1 || days > 365000 {
		return 0, &config.FieldError{Field: "AUDIT_RETENTION_DAYS"}
	}
	return days, nil
}
