package profile

import (
	"context"

	"golang.org/x/text/unicode/norm"
	"strings"
	"unicode"
	"unicode/utf16"
)

func NormalizeUsername(name string) string {
	return norm.NFC.String(strings.TrimFunc(name, func(r rune) bool { return unicode.IsSpace(r) || r == '\uFEFF' }))
}

func profileLength(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

func validProfileName(s string) bool {
	if n := profileLength(s); n == 0 || n > 20 {
		return false
	}
	lastSeparator := true
	for _, r := range s {
		separator := r == '-' || r == '_' || unicode.IsSpace(r) || r == '\uFEFF'
		if separator && lastSeparator {
			return false
		}
		if !separator && !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r >= 0xAC00 && r <= 0xD7AF || r >= 0x3040 && r <= 0x30FF || r >= 0x4E00 && r <= 0x9FAF || r >= 0x00C0 && r <= 0x1EF9) {
			return false
		}
		lastSeparator = separator
	}
	return !lastSeparator
}

func (s Service) Username(ctx context.Context, name, exclude string) Outcome {
	out := Outcome{Code: InvalidNameLength}
	if len(name) == 0 || profileLength(name) > 200 {
		return out
	}
	name = NormalizeUsername(name)
	if !validProfileName(name) {
		out.Code = InvalidName
		return out
	}
	ok, err := s.Names.NameAvailable(ctx, name, exclude)
	if err != nil {
		out.Cause, out.Code = err, NameLookupFailed
		return out
	}
	if ok {
		out.Code = NameAvailable
	} else {
		out.Code = NameTaken
	}
	return out
}
