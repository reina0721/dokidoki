package provider

import "strings"

// MaskName masks personal name characters so raw PII is never stored or echoed back.
func MaskName(name string) string {
	runes := []rune(strings.TrimSpace(name))
	switch len(runes) {
	case 0:
		return ""
	case 1:
		return "*"
	case 2:
		return string(runes[0]) + "*"
	default:
		return string(runes[0]) + strings.Repeat("*", len(runes)-2) + string(runes[len(runes)-1])
	}
}

// MaskDocument masks identity document numbers while keeping only minimal edge characters for display.
func MaskDocument(doc string) string {
	runes := []rune(strings.TrimSpace(doc))
	switch {
	case len(runes) == 0:
		return ""
	case len(runes) <= 4:
		return strings.Repeat("*", len(runes))
	case len(runes) <= 8:
		return string(runes[:1]) + strings.Repeat("*", len(runes)-3) + string(runes[len(runes)-2:])
	default:
		return string(runes[:3]) + strings.Repeat("*", len(runes)-7) + string(runes[len(runes)-4:])
	}
}
