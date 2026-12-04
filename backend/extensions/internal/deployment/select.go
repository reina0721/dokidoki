package deployment

import "strings"

func Select(values map[string]string, keys []string) map[string]string {
	selected := make(map[string]string, len(keys))
	for _, k := range keys {
		physical := k
		if old, ok := deploymentInputs[k]; ok {
			physical = old
		}
		if strings.HasPrefix(physical, "*_") && len(physical) > 2 {
			if v, ok := agreedValue(values, physical[1:]); ok {
				selected[k] = v
			}
		} else if v, ok := values[physical]; ok {
			selected[k] = v
		}
	}
	return selected
}

// A selected suffix input returns one value only when all non-empty matches
// agree. Neither the environment keys nor competing values leave the source.
func agreedValue(values map[string]string, suffix string) (string, bool) {
	var result string
	for key, value := range values {
		if value == "" || !strings.HasSuffix(key, suffix) {
			continue
		}
		if result != "" && result != value {
			return "", false
		}
		result = value
	}
	return result, result != ""
}
