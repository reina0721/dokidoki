package section

import (
	"slices"
	"strings"
)

func Select(values map[string]string, keys []string) map[string]string {
	selected := make(map[string]string, len(keys))
	for _, k := range keys {
		if strings.HasPrefix(k, "*_") && len(k) > 2 {
			v, ok, ambiguous := agreedValue(values, k[1:])
			_, usesNewSender := values["MAIL_FROM_ADDRESS"]
			if ok || (ambiguous && usesNewSender && k == "*_EMAIL_SENDER_ADDRESS" && slices.Contains(keys, "MAIL_FROM_ADDRESS")) {
				selected[k] = v
			}
		} else if v, ok := values[k]; ok {
			selected[k] = v
		}
	}
	return selected
}

// A selected suffix input returns one value only when all non-empty matches
// agree. Neither the environment keys nor competing values leave the source.
func agreedValue(values map[string]string, suffix string) (string, bool, bool) {
	var result string
	for key, value := range values {
		if value == "" || !strings.HasSuffix(key, suffix) {
			continue
		}
		if result != "" && result != value {
			return "", false, true
		}
		result = value
	}
	return result, result != "", false
}
