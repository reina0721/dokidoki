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

func (s Service) Username(ctx context.Context, name, exclude string) Reply {
	available := false
	out := Reply{Message: "检查用户名失败，参数不合法", IsAvailableUsername: &available}
	if len(name) == 0 || profileLength(name) > 200 {
		return out
	}
	name = NormalizeUsername(name)
	if !validProfileName(name) {
		available = true
		out.Message = "用户名不合法"
		return out
	}
	ok, err := s.Names.NameAvailable(ctx, name, exclude)
	if err != nil {
		out.Message = "检查用户名时出错，请求用户数据出错"
		return out
	}
	out.Success = true
	available = ok
	if ok {
		out.Message = "用户名可用"
	} else {
		out.Message = "用户名重复"
	}
	return out
}
