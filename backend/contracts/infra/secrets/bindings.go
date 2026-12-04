package secrets

import (
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"io"
	"maps"
	"strings"
)

// Bindings are deployed resource data. A selected reader receives a private
// snapshot, including the difference between an omitted and an empty selector.
type Bindings map[Resource]string

func (b Bindings) Clone() Bindings { return maps.Clone(b) }
func LoadBindings(s config.Section) (Bindings, error) {
	const field = "SECRET_RESOURCE_BINDINGS"
	raw, set := s.Lookup(field)
	out := Bindings{}
	if !set {
		return out, nil
	}
	invalid := &config.FieldError{Field: field}
	d := json.NewDecoder(strings.NewReader(raw))
	first, e := d.Token()
	if e != nil || first != json.Delim('{') {
		return nil, invalid
	}
	for d.More() {
		key, e := d.Token()
		if e != nil {
			return nil, invalid
		}
		name, ok := key.(string)
		if !ok || name == "" {
			return nil, invalid
		}
		resource := Resource(name)
		if _, duplicate := out[resource]; duplicate {
			return nil, invalid
		}
		value, e := d.Token()
		selector, ok := value.(string)
		if e != nil || !ok {
			return nil, invalid
		}
		out[resource] = selector
	}
	if close, e := d.Token(); e != nil || close != json.Delim('}') {
		return nil, invalid
	}
	if _, e := d.Token(); e != io.EOF {
		return nil, invalid
	}
	return out, nil
}
