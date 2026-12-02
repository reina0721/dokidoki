// Package maillocale owns the language policy for verification mail.
package maillocale

import "strings"

const fallback = "zh-Hans-CN"

// Choice is an immutable selection. A zero value lets Go callers supply
// the original clientLanguage directly without going through HTTP.
type Choice struct{ tag string }

func Select(raw string) Choice {
	switch strings.ReplaceAll(strings.TrimSpace(raw), "_", "-") {
	case "en", "en-US", "en-GB", "en-AU", "en-CA", "ii":
		return Choice{tag: "en"}
	case "tw", "cht", "zh-TW", "zh-HK", "zh-MO", "zh-Hant", "zh-Hant-TW", "zh-Hant-HK", "zh-Hant-MO":
		return Choice{tag: "zh-Hant-TW"}
	case "ja", "ja-JP":
		return Choice{tag: "ja"}
	case "ko", "ko-KR":
		return Choice{tag: "ko"}
	case "vi", "vi-VN":
		return Choice{tag: "vi"}
	case "id", "id-ID", "in", "in-ID":
		return Choice{tag: "id"}
	case "fr", "fr-FR", "fr-CA":
		return Choice{tag: "fr"}
	case "yue", "yue-HK", "zh-YUE", "zh-yue":
		return Choice{tag: "yue"}
	default:
		return Choice{tag: fallback}
	}
}

func (c Choice) Or(raw string) Choice {
	if c.tag == "" {
		return Select(raw)
	}
	return c
}

func (c Choice) Tag() string {
	if c.tag == "" {
		return fallback
	}
	return c.tag
}
