package mailcopy

import (
	"strings"
)

// NormalizeLocale applies the aliases accepted by the email API.
func NormalizeLocale(language string) string {
	switch strings.ReplaceAll(strings.TrimSpace(language), "_", "-") {
	case "en", "en-US", "en-GB", "en-AU", "en-CA", "ii":
		return "en"
	case "tw", "cht", "zh-TW", "zh-HK", "zh-MO", "zh-Hant", "zh-Hant-TW", "zh-Hant-HK", "zh-Hant-MO":
		return "zh-Hant-TW"
	case "ja", "ja-JP":
		return "ja"
	case "ko", "ko-KR":
		return "ko"
	case "vi", "vi-VN":
		return "vi"
	case "id", "id-ID", "in", "in-ID":
		return "id"
	case "fr", "fr-FR", "fr-CA":
		return "fr"
	case "yue", "yue-HK", "zh-YUE", "zh-yue":
		return "yue"
	default:
		return "zh-Hans-CN"
	}
}
