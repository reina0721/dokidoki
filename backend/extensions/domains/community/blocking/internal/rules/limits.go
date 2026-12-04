package rules

import "unicode/utf8"

func FitsBlockText(s string) bool {
	return utf8.RuneCountInString(s) <= 64
}

func Limit(kind BlockKind) (int64, bool) {
	switch kind {
	case BlockUser, BlockHide:
		return 500, true
	case BlockTag:
		return 100, true
	case BlockKeyword:
		return 200, true
	case BlockRegex:
		return 3, true
	default:
		return 0, false
	}
}
