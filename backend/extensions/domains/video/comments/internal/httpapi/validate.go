package httpapi

import "unicode/utf16"

type Validator interface{ ValidDTO(any, ...string) bool }

func ValidComment(v Validator, in Input) bool {
	if !v.ValidDTO(in, "VideoID", "Text") {
		return false
	}
	n := 0
	for _, r := range in.Text {
		n += utf16.RuneLen(r)
	}
	return n < 20000
}
