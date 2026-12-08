package datastore

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"time"
)

var timeType = reflect.TypeFor[time.Time]()
var rawJSONType = reflect.TypeFor[json.RawMessage]()

// ValidateFieldPath ensures a dot-separated document field path contains only safe
// identifier characters before drivers compile it into SQL JSON paths or index expressions.
func ValidateFieldPath(path string) error {
	if path == "" || len(path) > 256 {
		return fmt.Errorf("%w: invalid field path %q", ErrInvalidQuery, path)
	}
	for seg := range strings.SplitSeq(path, ".") {
		if seg == "" {
			return fmt.Errorf("%w: empty path segment in %q", ErrInvalidQuery, path)
		}
		for i := 0; i < len(seg); i++ {
			c := seg[i]
			valid := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' || c == '$'
			if !valid {
				return fmt.Errorf("%w: unsafe character %q in field path %q", ErrInvalidQuery, c, path)
			}
		}
	}
	return nil
}

// EncodeDoc converts a Go struct, pointer-to-struct, Document, or map[string]any into
// a canonical Document honoring `store:"name,omitempty"` tags with fallback to `json:"..."`.
func EncodeDoc(v any) (Document, error) {
	if v == nil {
		return nil, fmt.Errorf("%w: cannot encode nil document", ErrInvalidQuery)
	}
	if doc, ok := v.(Document); ok {
		return CloneDoc(doc), nil
	}
	if m, ok := v.(map[string]any); ok {
		return CloneDoc(Document(m)), nil
	}
	rv := reflect.ValueOf(v)
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil, fmt.Errorf("%w: cannot encode nil pointer", ErrInvalidQuery)
		}
		rv = rv.Elem()
	}
	if rv.Kind() == reflect.Map && rv.Type().Key().Kind() == reflect.String {
		out := make(Document, rv.Len())
		iter := rv.MapRange()
		for iter.Next() {
			val, err := encodeValue(iter.Value())
			if err != nil {
				return nil, err
			}
			out[iter.Key().String()] = val
		}
		return out, nil
	}
	if rv.Kind() != reflect.Struct {
		return nil, fmt.Errorf("%w: document must be struct or map, got %T", ErrInvalidQuery, v)
	}
	out := make(Document)
	if err := encodeStructInto(rv, out); err != nil {
		return nil, err
	}
	return out, nil
}

func encodeStructInto(rv reflect.Value, dst Document) error {
	rt := rv.Type()
	for i := 0; i < rt.NumField(); i++ {
		sf := rt.Field(i)
		if !sf.IsExported() {
			continue
		}
		fv := rv.Field(i)
		name, omitempty, inline, skip := parseStructTag(sf)
		if skip {
			continue
		}
		if inline {
			ev := fv
			for ev.Kind() == reflect.Pointer {
				if ev.IsNil() {
					break
				}
				ev = ev.Elem()
			}
			if ev.Kind() == reflect.Struct && ev.Type() != timeType {
				if err := encodeStructInto(ev, dst); err != nil {
					return err
				}
				continue
			}
		}
		if omitempty && isEmptyValue(fv) {
			continue
		}
		val, err := encodeValue(fv)
		if err != nil {
			return err
		}
		dst[name] = val
	}
	return nil
}

func encodeValue(rv reflect.Value) (any, error) {
	if !rv.IsValid() {
		return nil, nil
	}
	for rv.Kind() == reflect.Interface || rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil, nil
		}
		rv = rv.Elem()
	}
	if rv.Type() == timeType {
		return rv.Interface().(time.Time).UTC(), nil
	}
	if rv.Type() == rawJSONType {
		raw := rv.Bytes()
		if len(raw) == 0 {
			return nil, nil
		}
		return decodeRawJSONAny(raw)
	}
	switch rv.Kind() {
	case reflect.Bool:
		return rv.Bool(), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int(), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		u := rv.Uint()
		if u <= math.MaxInt64 {
			return int64(u), nil
		}
		return u, nil
	case reflect.Float32, reflect.Float64:
		return rv.Float(), nil
	case reflect.String:
		return rv.String(), nil
	case reflect.Slice:
		if rv.IsNil() {
			return nil, nil
		}
		if rv.Type().Elem().Kind() == reflect.Uint8 {
			cp := make([]byte, rv.Len())
			copy(cp, rv.Bytes())
			return cp, nil
		}
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			elem, err := encodeValue(rv.Index(i))
			if err != nil {
				return nil, err
			}
			out[i] = elem
		}
		return out, nil
	case reflect.Array:
		if rv.Type().Elem().Kind() == reflect.Uint8 {
			cp := make([]byte, rv.Len())
			for i := 0; i < rv.Len(); i++ {
				cp[i] = byte(rv.Index(i).Uint())
			}
			return cp, nil
		}
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			elem, err := encodeValue(rv.Index(i))
			if err != nil {
				return nil, err
			}
			out[i] = elem
		}
		return out, nil
	case reflect.Map:
		if rv.IsNil() {
			return nil, nil
		}
		if rv.Type().Key().Kind() != reflect.String {
			return nil, fmt.Errorf("%w: unsupported non-string map key %s", ErrInvalidQuery, rv.Type().Key())
		}
		out := make(map[string]any, rv.Len())
		iter := rv.MapRange()
		for iter.Next() {
			elem, err := encodeValue(iter.Value())
			if err != nil {
				return nil, err
			}
			out[iter.Key().String()] = elem
		}
		return out, nil
	case reflect.Struct:
		out := make(Document)
		if err := encodeStructInto(rv, out); err != nil {
			return nil, err
		}
		return map[string]any(out), nil
	default:
		return nil, fmt.Errorf("%w: unsupported value type %s", ErrInvalidQuery, rv.Type())
	}
}

// DecodeDoc populates out (pointer to struct, Document, or map[string]any) from doc.
func DecodeDoc(doc Document, out any) error {
	if out == nil {
		return nil
	}
	if dst, ok := out.(*Document); ok {
		*dst = CloneDoc(doc)
		return nil
	}
	if dst, ok := out.(*map[string]any); ok {
		*dst = map[string]any(CloneDoc(doc))
		return nil
	}
	rv := reflect.ValueOf(out)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return fmt.Errorf("%w: decode destination must be non-nil pointer, got %T", ErrInvalidQuery, out)
	}
	return decodeValue(map[string]any(doc), rv.Elem())
}

// DecodeSlice populates outSlicePtr (pointer to slice of T or *T) from docs.
func DecodeSlice(docs []Document, outSlicePtr any) error {
	if outSlicePtr == nil {
		return nil
	}
	rv := reflect.ValueOf(outSlicePtr)
	if rv.Kind() != reflect.Pointer || rv.IsNil() || rv.Elem().Kind() != reflect.Slice {
		return fmt.Errorf("%w: slice destination must be pointer to slice, got %T", ErrInvalidQuery, outSlicePtr)
	}
	sliceType := rv.Elem().Type()
	elemType := sliceType.Elem()
	res := reflect.MakeSlice(sliceType, len(docs), len(docs))
	for i, d := range docs {
		target := res.Index(i)
		if elemType.Kind() == reflect.Pointer {
			ptr := reflect.New(elemType.Elem())
			if err := decodeValue(map[string]any(d), ptr.Elem()); err != nil {
				return err
			}
			target.Set(ptr)
		} else {
			if err := decodeValue(map[string]any(d), target); err != nil {
				return err
			}
		}
	}
	rv.Elem().Set(res)
	return nil
}

func decodeValue(src any, dst reflect.Value) error {
	if !dst.CanSet() {
		return nil
	}
	if src == nil {
		dst.Set(reflect.Zero(dst.Type()))
		return nil
	}
	if dst.Kind() == reflect.Pointer {
		if dst.IsNil() {
			dst.Set(reflect.New(dst.Type().Elem()))
		}
		return decodeValue(src, dst.Elem())
	}
	if dst.Kind() == reflect.Interface {
		if dst.NumMethod() == 0 {
			dst.Set(reflect.ValueOf(cloneAny(src)))
			return nil
		}
		return fmt.Errorf("%w: cannot decode into non-empty interface %s", ErrInvalidQuery, dst.Type())
	}
	if dst.Type() == timeType {
		t, err := coerceTime(src)
		if err != nil {
			return err
		}
		dst.Set(reflect.ValueOf(t))
		return nil
	}
	if dst.Type() == rawJSONType {
		raw, err := json.Marshal(normalizeForJSON(src))
		if err != nil {
			return err
		}
		dst.Set(reflect.ValueOf(json.RawMessage(raw)))
		return nil
	}
	switch dst.Kind() {
	case reflect.Bool:
		b, ok := coerceBool(src)
		if !ok {
			return fmt.Errorf("%w: cannot decode %T into bool", ErrInvalidQuery, src)
		}
		dst.SetBool(b)
		return nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, ok := coerceInt64(src)
		if !ok {
			return fmt.Errorf("%w: cannot decode %T into %s", ErrInvalidQuery, src, dst.Type())
		}
		dst.SetInt(n)
		return nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		u, ok := coerceUint64(src)
		if !ok {
			return fmt.Errorf("%w: cannot decode %T into %s", ErrInvalidQuery, src, dst.Type())
		}
		dst.SetUint(u)
		return nil
	case reflect.Float32, reflect.Float64:
		f, ok := coerceFloat64(src)
		if !ok {
			return fmt.Errorf("%w: cannot decode %T into %s", ErrInvalidQuery, src, dst.Type())
		}
		dst.SetFloat(f)
		return nil
	case reflect.String:
		switch v := src.(type) {
		case string:
			dst.SetString(v)
		case []byte:
			dst.SetString(string(v))
		case time.Time:
			dst.SetString(v.UTC().Format(time.RFC3339Nano))
		default:
			dst.SetString(fmt.Sprint(v))
		}
		return nil
	case reflect.Slice:
		if dst.Type().Elem().Kind() == reflect.Uint8 {
			b, err := coerceBytes(src)
			if err != nil {
				return err
			}
			dst.SetBytes(b)
			return nil
		}
		items, ok := coerceSlice(src)
		if !ok {
			return fmt.Errorf("%w: cannot decode %T into slice %s", ErrInvalidQuery, src, dst.Type())
		}
		sl := reflect.MakeSlice(dst.Type(), len(items), len(items))
		for i, item := range items {
			if err := decodeValue(item, sl.Index(i)); err != nil {
				return err
			}
		}
		dst.Set(sl)
		return nil
	case reflect.Array:
		items, ok := coerceSlice(src)
		if !ok {
			return fmt.Errorf("%w: cannot decode %T into array %s", ErrInvalidQuery, src, dst.Type())
		}
		for i := 0; i < dst.Len() && i < len(items); i++ {
			if err := decodeValue(items[i], dst.Index(i)); err != nil {
				return err
			}
		}
		return nil
	case reflect.Map:
		m, ok := coerceMap(src)
		if !ok {
			return fmt.Errorf("%w: cannot decode %T into map %s", ErrInvalidQuery, src, dst.Type())
		}
		if dst.Type().Key().Kind() != reflect.String {
			return fmt.Errorf("%w: non-string map key %s", ErrInvalidQuery, dst.Type().Key())
		}
		out := reflect.MakeMapWithSize(dst.Type(), len(m))
		for k, v := range m {
			ev := reflect.New(dst.Type().Elem()).Elem()
			if err := decodeValue(v, ev); err != nil {
				return err
			}
			out.SetMapIndex(reflect.ValueOf(k).Convert(dst.Type().Key()), ev)
		}
		dst.Set(out)
		return nil
	case reflect.Struct:
		m, ok := coerceMap(src)
		if !ok {
			return fmt.Errorf("%w: cannot decode %T into struct %s", ErrInvalidQuery, src, dst.Type())
		}
		return decodeMapIntoStruct(m, dst)
	default:
		return fmt.Errorf("%w: unsupported decode destination %s", ErrInvalidQuery, dst.Type())
	}
}

func decodeMapIntoStruct(m map[string]any, dst reflect.Value) error {
	rt := dst.Type()
	for i := 0; i < rt.NumField(); i++ {
		sf := rt.Field(i)
		if !sf.IsExported() {
			continue
		}
		fv := dst.Field(i)
		name, _, inline, skip := parseStructTag(sf)
		if skip {
			continue
		}
		if inline {
			target := fv
			if target.Kind() == reflect.Pointer {
				if target.IsNil() {
					target.Set(reflect.New(target.Type().Elem()))
				}
				target = target.Elem()
			}
			if target.Kind() == reflect.Struct && target.Type() != timeType {
				if err := decodeMapIntoStruct(m, target); err != nil {
					return err
				}
				continue
			}
		}
		val, found := m[name]
		if !found {
			for k, v := range m {
				if strings.EqualFold(k, name) {
					val = v
					found = true
					break
				}
			}
		}
		if !found {
			continue
		}
		if err := decodeValue(val, fv); err != nil {
			return err
		}
	}
	return nil
}

// MarshalCanonicalJSON encodes doc to deterministic JSON preserving RFC3339Nano timestamps and base64 bytes.
func MarshalCanonicalJSON(doc Document) ([]byte, error) {
	return json.Marshal(normalizeForJSON(map[string]any(doc)))
}

// UnmarshalCanonicalJSON decodes JSON bytes into a canonical Document preserving exact int64 numbers.
func UnmarshalCanonicalJSON(raw []byte) (Document, error) {
	if len(raw) == 0 {
		return Document{}, nil
	}
	val, err := decodeRawJSONAny(raw)
	if err != nil {
		return nil, err
	}
	m, ok := val.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: JSON root must be object", ErrInvalidQuery)
	}
	return Document(m), nil
}

func decodeRawJSONAny(raw []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return normalizeDecodedJSON(v), nil
}

func normalizeDecodedJSON(v any) any {
	switch x := v.(type) {
	case json.Number:
		s := x.String()
		if !strings.ContainsAny(s, ".eE") {
			if n, err := strconv.ParseInt(s, 10, 64); err == nil {
				return n
			}
			if u, err := strconv.ParseUint(s, 10, 64); err == nil {
				return u
			}
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return f
		}
		return s
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = normalizeDecodedJSON(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = normalizeDecodedJSON(val)
		}
		return out
	default:
		return x
	}
}

func normalizeForJSON(v any) any {
	switch x := v.(type) {
	case time.Time:
		return x.UTC().Format(time.RFC3339Nano)
	case Document:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = normalizeForJSON(val)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = normalizeForJSON(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = normalizeForJSON(val)
		}
		return out
	default:
		return x
	}
}

// CloneDoc performs a deep copy of doc.
func CloneDoc(doc Document) Document {
	if doc == nil {
		return nil
	}
	out := make(Document, len(doc))
	for k, v := range doc {
		out[k] = cloneAny(v)
	}
	return out
}

func cloneAny(v any) any {
	switch x := v.(type) {
	case Document:
		return map[string]any(CloneDoc(x))
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = cloneAny(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = cloneAny(val)
		}
		return out
	case []byte:
		cp := make([]byte, len(x))
		copy(cp, x)
		return cp
	default:
		return x
	}
}

// EnsureDocID extracts or generates the canonical string primary key ("_id" or custom pkField)
// and stamps it into doc if missing.
func EnsureDocID(doc Document, pkField string) string {
	if pkField == "" {
		pkField = "_id"
	}
	if raw, ok := ExtractPath(doc, pkField); ok && raw != nil {
		if s := fmt.Sprint(raw); s != "" && s != "<nil>" {
			if _, hasID := doc["_id"]; !hasID && pkField != "_id" {
				doc["_id"] = s
			}
			return s
		}
	}
	if raw, ok := doc["_id"]; ok && raw != nil {
		if s := fmt.Sprint(raw); s != "" && s != "<nil>" {
			return s
		}
	}
	id := NewID()
	doc["_id"] = id
	if pkField != "_id" {
		SetPath(doc, pkField, id)
	}
	return id
}

func parseStructTag(sf reflect.StructField) (name string, omitempty, inline, skip bool) {
	tag := sf.Tag.Get("store")
	if tag == "" {
		tag = sf.Tag.Get("json")
	}
	if tag == "-" {
		return "", false, false, true
	}
	if tag == "" {
		if sf.Anonymous {
			return sf.Name, false, true, false
		}
		return sf.Name, false, false, false
	}
	parts := strings.Split(tag, ",")
	name = parts[0]
	for _, opt := range parts[1:] {
		switch opt {
		case "omitempty":
			omitempty = true
		case "inline":
			inline = true
		}
	}
	if name == "" {
		if sf.Anonymous || inline {
			return sf.Name, omitempty, true, false
		}
		name = sf.Name
	}
	return name, omitempty, inline, false
}

func isEmptyValue(v reflect.Value) bool {
	if !v.IsValid() {
		return true
	}
	if v.Type() == timeType {
		return v.Interface().(time.Time).IsZero()
	}
	switch v.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String:
		return v.Len() == 0
	case reflect.Bool:
		return !v.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return v.Int() == 0
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return v.Uint() == 0
	case reflect.Float32, reflect.Float64:
		return v.Float() == 0
	case reflect.Interface, reflect.Pointer:
		return v.IsNil()
	}
	return false
}

func coerceBool(v any) (bool, bool) {
	switch x := v.(type) {
	case bool:
		return x, true
	case int64:
		return x != 0, true
	case int:
		return x != 0, true
	default:
		return false, false
	}
}

func coerceInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case int:
		return int64(x), true
	case int32:
		return int64(x), true
	case int16:
		return int64(x), true
	case int8:
		return int64(x), true
	case uint64:
		if x <= math.MaxInt64 {
			return int64(x), true
		}
		return 0, false
	case uint:
		return int64(x), true
	case uint32:
		return int64(x), true
	case float64:
		return int64(x), true
	case float32:
		return int64(x), true
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return n, true
		}
		if f, err := x.Float64(); err == nil {
			return int64(f), true
		}
		return 0, false
	case string:
		n, err := strconv.ParseInt(x, 10, 64)
		return n, err == nil
	default:
		return 0, false
	}
}

func coerceUint64(v any) (uint64, bool) {
	switch x := v.(type) {
	case uint64:
		return x, true
	case uint:
		return uint64(x), true
	case uint32:
		return uint64(x), true
	case int64:
		if x >= 0 {
			return uint64(x), true
		}
		return 0, false
	case int:
		if x >= 0 {
			return uint64(x), true
		}
		return 0, false
	case float64:
		if x >= 0 {
			return uint64(x), true
		}
		return 0, false
	case json.Number:
		if n, err := strconv.ParseUint(x.String(), 10, 64); err == nil {
			return n, true
		}
		return 0, false
	default:
		return 0, false
	}
}

func coerceFloat64(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int64:
		return float64(x), true
	case int:
		return float64(x), true
	case int32:
		return float64(x), true
	case uint64:
		return float64(x), true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(x, 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func coerceTime(v any) (time.Time, error) {
	switch x := v.(type) {
	case time.Time:
		return x.UTC(), nil
	case string:
		if x == "" {
			return time.Time{}, nil
		}
		if t, err := time.Parse(time.RFC3339Nano, x); err == nil {
			return t.UTC(), nil
		}
		if t, err := time.Parse(time.RFC3339, x); err == nil {
			return t.UTC(), nil
		}
		return time.Time{}, fmt.Errorf("%w: invalid timestamp %q", ErrInvalidQuery, x)
	case int64:
		return time.UnixMilli(x).UTC(), nil
	case float64:
		return time.UnixMilli(int64(x)).UTC(), nil
	default:
		return time.Time{}, fmt.Errorf("%w: cannot decode %T into time.Time", ErrInvalidQuery, v)
	}
}

func coerceBytes(v any) ([]byte, error) {
	switch x := v.(type) {
	case []byte:
		cp := make([]byte, len(x))
		copy(cp, x)
		return cp, nil
	case string:
		b, err := base64.StdEncoding.DecodeString(x)
		if err != nil {
			return []byte(x), nil
		}
		return b, nil
	case []any:
		out := make([]byte, len(x))
		for i, item := range x {
			n, ok := coerceInt64(item)
			if !ok {
				return nil, errors.New("invalid byte element")
			}
			out[i] = byte(n)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("%w: cannot decode %T into []byte", ErrInvalidQuery, v)
	}
}

func coerceSlice(v any) ([]any, bool) {
	if s, ok := v.([]any); ok {
		return s, true
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return nil, false
	}
	out := make([]any, rv.Len())
	for i := 0; i < rv.Len(); i++ {
		out[i] = rv.Index(i).Interface()
	}
	return out, true
}

func coerceMap(v any) (map[string]any, bool) {
	switch x := v.(type) {
	case Document:
		return map[string]any(x), true
	case map[string]any:
		return x, true
	default:
		return nil, false
	}
}
