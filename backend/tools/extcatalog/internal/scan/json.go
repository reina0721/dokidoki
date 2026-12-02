// Package scan reads declarations and Go signatures without executing extension code.
package scan

import (
	"bytes"
	"encoding"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
)

// The standard decoder is deliberately permissive about duplicate and
// case-insensitive fields. Declarations are an interchange protocol: a typo
// must not silently weaken a requirement or change which unit is selected.
func ReadJSON(path string, dest any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if err = shape(dec, reflect.TypeOf(dest).Elem()); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if _, err = dec.Token(); err != io.EOF {
		return fmt.Errorf("%s: trailing input", path)
	}
	if err = json.Unmarshal(data, dest); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func shape(dec *json.Decoder, typ reflect.Type) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if tok == nil {
		return fmt.Errorf("null is not a declaration value")
	}
	if reflect.PointerTo(typ).Implements(reflect.TypeFor[encoding.TextUnmarshaler]()) {
		if _, ok := tok.(string); !ok {
			return fmt.Errorf("expected a version string")
		}
		return nil
	}
	switch typ.Kind() {
	case reflect.Struct, reflect.Map:
		if tok != json.Delim('{') {
			return fmt.Errorf("expected object for %s", typ)
		}
		fields := map[string]reflect.StructField{}
		if typ.Kind() == reflect.Struct {
			for _, field := range reflect.VisibleFields(typ) {
				if field.IsExported() && !field.Anonymous {
					fields[strings.Split(field.Tag.Get("json"), ",")[0]] = field
				}
			}
		}
		seen := map[string]bool{}
		for dec.More() {
			t, e := dec.Token()
			if e != nil {
				return e
			}
			key := t.(string)
			if seen[key] {
				return fmt.Errorf("duplicate field %q", key)
			}
			seen[key] = true
			var next reflect.Type
			if typ.Kind() == reflect.Map {
				next = typ.Elem()
			} else {
				f, ok := fields[key]
				if !ok {
					return fmt.Errorf("unknown field %q", key)
				}
				next = f.Type
			}
			if err := shape(dec, next); err != nil {
				return fmt.Errorf("%s: %w", key, err)
			}
		}
		for key, f := range fields {
			if !strings.Contains(f.Tag.Get("json"), ",omitempty") && !seen[key] {
				return fmt.Errorf("missing field %q", key)
			}
		}
		_, err = dec.Token()
		return err
	case reflect.Slice:
		if tok != json.Delim('[') {
			return fmt.Errorf("expected array for %s", typ)
		}
		for dec.More() {
			if err := shape(dec, typ.Elem()); err != nil {
				return err
			}
		}
		_, err = dec.Token()
		return err
	default:
		if _, ok := tok.(json.Delim); ok {
			return fmt.Errorf("unexpected nested value for %s", typ)
		}
		return nil
	}
}
