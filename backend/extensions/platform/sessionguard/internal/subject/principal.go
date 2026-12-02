package subject

import (
	"regexp"
	"strconv"
	"strings"
)

// AccountSubject identifies an account by exactly one of the two stored keys.
// A pointer distinguishes the valid UID 0 from an absent UID.
type AccountSubject = struct {
	UUID string
	UID  *int64
}

const MaxUID int64 = 1<<53 - 1

var decimalPrefix = regexp.MustCompile(`^[+-]?[0-9]+`)

// DecimalPrefix reads the signed decimal prefix accepted in cookie and query fields.
func DecimalPrefix(raw string) (int64, bool) {
	uid, err := strconv.ParseInt(decimalPrefix.FindString(strings.TrimSpace(raw)), 10, 64)
	return uid, err == nil
}
