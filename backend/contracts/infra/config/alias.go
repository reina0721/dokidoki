package config

import "errors"

// Alias compares one current input with its separately sampled previous value.
// Empty strings remain present. The returned source identifies a safe field for
// a subsequent parse error. Numeric loaders may supply their own equivalence.
func Alias(s Section, current, previous string, equal func(string, string) bool) (value, field string, present bool, err error) {
	v, now := s.Lookup(current)
	old, before := s.Lookup(previous)
	if now && before && v != old && (equal == nil || !equal(v, old)) {
		return "", current, false, &FieldError{Field: current}
	}
	if now {
		return v, current, true, nil
	}
	if before {
		return old, previous, true, nil
	}
	return "", current, false, nil
}

// Values is a bounded input map for a typed settings parser.
type Values map[string]string

func (v Values) Lookup(key string) (string, bool) { value, ok := v[key]; return value, ok }

// SourceError reports the selected spelling of a known native validation error.
func SourceError(err error, fields map[string]string) error {
	var bad *FieldError
	if errors.As(err, &bad) && bad != nil {
		if k := fields[bad.Field]; k != "" {
			return &FieldError{Field: k}
		}
	}
	return err
}
