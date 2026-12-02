package section

func Select(values map[string]string, keys []string) map[string]string {
	selected := make(map[string]string, len(keys))
	for _, k := range keys {
		if v, ok := values[k]; ok {
			selected[k] = v
		}
	}
	return selected
}
