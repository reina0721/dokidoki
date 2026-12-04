package deployment

import (
	"encoding/json"
	"io"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

// ResourceBindings accepts a JSON object of logical names to physical IDs.
// The previous inputs have already been projected by the selected release.
func ResourceBindings(s config.Section) (map[string]string, error) {
	result := map[string]string{}
	for _, field := range []string{"PREVIOUS_RESOURCE_BINDINGS_FALLBACK", "PREVIOUS_RESOURCE_BINDINGS", "SECRET_RESOURCE_BINDINGS"} {
		raw, ok := s.Lookup(field)
		if !ok {
			continue
		}
		entries, valid := resourceMap(raw)
		if !valid {
			return nil, &config.FieldError{Field: field}
		}
		for name, value := range entries {
			if old, found := result[name]; found && old != value {
				return nil, &config.FieldError{Field: field}
			}
			result[name] = value
		}
	}
	return result, nil
}
func resourceMap(raw string) (map[string]string, bool) {
	d := json.NewDecoder(strings.NewReader(raw))
	start, err := d.Token()
	if err != nil || start != json.Delim('{') {
		return nil, false
	}
	values := map[string]string{}
	for d.More() {
		key, err := d.Token()
		name, ok := key.(string)
		if err != nil || !ok || name == "" {
			return nil, false
		}
		if _, duplicate := values[name]; duplicate {
			return nil, false
		}
		token, err := d.Token()
		value, ok := token.(string)
		if err != nil || !ok {
			return nil, false
		}
		values[name] = value
	}
	end, err := d.Token()
	if err != nil || end != json.Delim('}') {
		return nil, false
	}
	_, err = d.Token()
	return values, err == io.EOF
}
