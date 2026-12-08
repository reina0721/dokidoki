package datastore

import (
	"cmp"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"
)

// ExtractPath looks up a dot-separated field path inside doc.
// Returns (value, true) if present, or (nil, false) if missing.
func ExtractPath(doc Document, path string) (any, bool) {
	if doc == nil || path == "" {
		return nil, false
	}
	parts := strings.Split(path, ".")
	var cur any = map[string]any(doc)
	for _, seg := range parts {
		m, ok := coerceMap(cur)
		if !ok {
			return nil, false
		}
		next, exists := m[seg]
		if !exists {
			return nil, false
		}
		cur = next
	}
	return cur, true
}

// ExtractPathValues extracts all candidate values reachable via a dot-separated path,
// automatically traversing arrays of sub-documents (matching MongoDB/JSONPath semantics).
func ExtractPathValues(doc Document, path string) ([]any, bool) {
	if doc == nil || path == "" {
		return nil, false
	}
	parts := strings.Split(path, ".")
	return extractRecursive(map[string]any(doc), parts)
}

func extractRecursive(cur any, parts []string) ([]any, bool) {
	if len(parts) == 0 {
		return []any{cur}, true
	}
	if sl, ok := cur.([]any); ok {
		var vals []any
		foundAny := false
		for _, elem := range sl {
			sub, ok := extractRecursive(elem, parts)
			if ok {
				foundAny = true
				vals = append(vals, sub...)
			}
		}
		return vals, foundAny
	}
	m, ok := coerceMap(cur)
	if !ok {
		return nil, false
	}
	next, exists := m[parts[0]]
	if !exists {
		return nil, false
	}
	return extractRecursive(next, parts[1:])
}

// SetPath sets a dot-separated path inside doc, creating intermediate maps as needed.
func SetPath(doc Document, path string, val any) {
	if doc == nil || path == "" {
		return
	}
	encoded := canonicalizeScalarOrComposite(val)
	parts := strings.Split(path, ".")
	cur := map[string]any(doc)
	for i := 0; i < len(parts)-1; i++ {
		seg := parts[i]
		next, ok := cur[seg]
		if ok {
			if m, isMap := coerceMap(next); isMap {
				cur = m
				continue
			}
		}
		m := map[string]any{}
		cur[seg] = m
		cur = m
	}
	cur[parts[len(parts)-1]] = encoded
}

// UnsetPath deletes a dot-separated path from doc if present.
func UnsetPath(doc Document, path string) {
	if doc == nil || path == "" {
		return
	}
	parts := strings.Split(path, ".")
	cur := map[string]any(doc)
	for i := 0; i < len(parts)-1; i++ {
		next, ok := cur[parts[i]]
		if !ok {
			return
		}
		m, isMap := coerceMap(next)
		if !isMap {
			return
		}
		cur = m
	}
	delete(cur, parts[len(parts)-1])
}

func canonicalizeScalarOrComposite(val any) any {
	if val == nil {
		return nil
	}
	encoded, err := encodeValue(reflect.ValueOf(val))
	if err != nil {
		return val
	}
	return encoded
}

// MatchFilter evaluates Filter deterministically against doc.
func MatchFilter(doc Document, f Filter) (bool, error) {
	if f.IsEmpty() {
		return true, nil
	}
	switch f.Op {
	case OpAnd:
		for _, child := range f.Children {
			ok, err := MatchFilter(doc, child)
			if err != nil || !ok {
				return false, err
			}
		}
		return true, nil
	case OpOr:
		if len(f.Children) == 0 {
			return true, nil
		}
		for _, child := range f.Children {
			ok, err := MatchFilter(doc, child)
			if err != nil {
				return false, err
			}
			if ok {
				return true, nil
			}
		}
		return false, nil
	case OpNot:
		if f.Sub == nil {
			return true, nil
		}
		ok, err := MatchFilter(doc, *f.Sub)
		if err != nil {
			return false, err
		}
		return !ok, nil
	case OpExists:
		want, _ := f.Value.(bool)
		_, found := ExtractPathValues(doc, f.Field)
		return found == want, nil
	case OpFieldCmp:
		lv, lok := ExtractPath(doc, f.Field)
		rv, rok := ExtractPath(doc, f.RightField)
		if !lok || !rok {
			return false, nil
		}
		return compareOp(lv, rv, f.SubOp), nil
	case OpElemMatch:
		if f.Sub == nil {
			return false, fmt.Errorf("%w: elem_match missing sub-filter", ErrInvalidQuery)
		}
		raw, ok := ExtractPath(doc, f.Field)
		if !ok {
			return false, nil
		}
		items, ok := coerceSlice(raw)
		if !ok {
			return false, nil
		}
		for _, item := range items {
			if m, isMap := coerceMap(item); isMap {
				matched, err := MatchFilter(Document(m), *f.Sub)
				if err != nil {
					return false, err
				}
				if matched {
					return true, nil
				}
			} else {
				matched, err := MatchFilter(Document{"": item}, *f.Sub)
				if err != nil {
					return false, err
				}
				if matched {
					return true, nil
				}
			}
		}
		return false, nil
	case OpEq, OpNe, OpGt, OpGte, OpLt, OpLte, OpIn, OpNin, OpContains, OpPrefix, OpRegex:
		vals, found := ExtractPathValues(doc, f.Field)
		if !found {
			if f.Op == OpEq && f.Value == nil {
				return true, nil
			}
			if f.Op == OpNe && f.Value != nil {
				return true, nil
			}
			if f.Op == OpNin {
				return true, nil
			}
			return false, nil
		}
		// Flatten direct array values for scalar/in/nin matching.
		expanded := make([]any, 0, len(vals))
		for _, v := range vals {
			if sl, isSlice := v.([]any); isSlice {
				expanded = append(expanded, sl...)
				// Keep the slice itself too when comparing against a slice or nil.
				if len(sl) == 0 {
					expanded = append(expanded, sl)
				}
			} else {
				expanded = append(expanded, v)
			}
		}
		return matchExpandedValues(expanded, f)
	default:
		return false, fmt.Errorf("%w: unknown filter op %q", ErrInvalidQuery, f.Op)
	}
}

func matchExpandedValues(vals []any, f Filter) (bool, error) {
	switch f.Op {
	case OpEq:
		target := canonicalizeScalarOrComposite(f.Value)
		for _, v := range vals {
			if EqualValues(v, target) {
				return true, nil
			}
		}
		return false, nil
	case OpNe:
		target := canonicalizeScalarOrComposite(f.Value)
		for _, v := range vals {
			if EqualValues(v, target) {
				return false, nil
			}
		}
		return true, nil
	case OpGt, OpGte, OpLt, OpLte:
		target := canonicalizeScalarOrComposite(f.Value)
		for _, v := range vals {
			if compareOp(v, target, f.Op) {
				return true, nil
			}
		}
		return false, nil
	case OpIn:
		for _, v := range vals {
			for _, candidate := range f.Values {
				if EqualValues(v, canonicalizeScalarOrComposite(candidate)) {
					return true, nil
				}
			}
		}
		return false, nil
	case OpNin:
		for _, v := range vals {
			for _, candidate := range f.Values {
				if EqualValues(v, canonicalizeScalarOrComposite(candidate)) {
					return false, nil
				}
			}
		}
		return true, nil
	case OpContains:
		needle := fmt.Sprint(f.Value)
		if f.CaseInsensitive {
			needle = strings.ToLower(needle)
		}
		for _, v := range vals {
			s, ok := v.(string)
			if !ok {
				continue
			}
			if f.CaseInsensitive {
				if strings.Contains(strings.ToLower(s), needle) {
					return true, nil
				}
			} else if strings.Contains(s, needle) {
				return true, nil
			}
		}
		return false, nil
	case OpPrefix:
		prefix := fmt.Sprint(f.Value)
		if f.CaseInsensitive {
			prefix = strings.ToLower(prefix)
		}
		for _, v := range vals {
			s, ok := v.(string)
			if !ok {
				continue
			}
			if f.CaseInsensitive {
				if strings.HasPrefix(strings.ToLower(s), prefix) {
					return true, nil
				}
			} else if strings.HasPrefix(s, prefix) {
				return true, nil
			}
		}
		return false, nil
	case OpRegex:
		pat := fmt.Sprint(f.Value)
		if f.CaseInsensitive {
			pat = "(?i)" + pat
		}
		re, err := regexp.Compile(pat)
		if err != nil {
			return false, fmt.Errorf("%w: invalid regex %q: %v", ErrInvalidQuery, pat, err)
		}
		for _, v := range vals {
			s, ok := v.(string)
			if ok && re.MatchString(s) {
				return true, nil
			}
		}
		return false, nil
	default:
		return false, fmt.Errorf("%w: unsupported operator %q", ErrInvalidQuery, f.Op)
	}
}

func compareOp(a, b any, op CmpOp) bool {
	if a == nil || b == nil {
		if op == OpEq {
			return a == nil && b == nil
		}
		if op == OpNe {
			return (a == nil) != (b == nil)
		}
		return false
	}
	c, ok := CompareValues(a, b)
	if !ok {
		return op == OpNe
	}
	switch op {
	case OpEq:
		return c == 0
	case OpNe:
		return c != 0
	case OpGt:
		return c > 0
	case OpGte:
		return c >= 0
	case OpLt:
		return c < 0
	case OpLte:
		return c <= 0
	default:
		return false
	}
}

// EqualValues reports canonical equality across scalar, numeric, timestamp, and composite values.
func EqualValues(a, b any) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if c, ok := CompareValues(a, b); ok {
		return c == 0
	}
	return reflect.DeepEqual(a, b)
}

// CompareValues compares two canonical values with total ordering for identical/compatible types.
// Returns (cmpResult, true) when comparable, or (0, false) for incompatible non-orderable types.
func CompareValues(a, b any) (int, bool) {
	if a == nil && b == nil {
		return 0, true
	}
	if a == nil {
		return -1, true
	}
	if b == nil {
		return 1, true
	}
	// Numbers (int64 / uint64 / float64 / json.Number)
	if ai, aok := asExactInt(a); aok {
		if bi, bok := asExactInt(b); bok {
			return cmp.Compare(ai, bi), true
		}
		if bf, bok := asFloat(b); bok {
			return cmp.Compare(float64(ai), bf), true
		}
	}
	if af, aok := asFloat(a); aok {
		if bf, bok := asFloat(b); bok {
			return cmp.Compare(af, bf), true
		}
	}
	// Booleans
	if ab, aok := a.(bool); aok {
		if bb, bok := b.(bool); bok {
			switch {
			case ab == bb:
				return 0, true
			case !ab && bb:
				return -1, true
			default:
				return 1, true
			}
		}
	}
	// Timestamps (also compare RFC3339 strings against time.Time seamlessly)
	if at, aok := a.(time.Time); aok {
		if bt, err := coerceTime(b); err == nil {
			return at.UTC().Compare(bt.UTC()), true
		}
	}
	if bt, bok := b.(time.Time); bok {
		if at, err := coerceTime(a); err == nil {
			return at.UTC().Compare(bt.UTC()), true
		}
	}
	// Strings
	if as, aok := a.(string); aok {
		if bs, bok := b.(string); bok {
			return strings.Compare(as, bs), true
		}
	}
	return 0, false
}

func asExactInt(v any) (int64, bool) {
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
	case json.Number:
		if !strings.ContainsAny(x.String(), ".eE") {
			n, err := x.Int64()
			return n, err == nil
		}
	}
	return 0, false
}

func asFloat(v any) (float64, bool) {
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
	}
	return 0, false
}

// SeedUpsertFilter copies top-level equality predicates from filter into a freshly
// created upsert document before ApplyMutation(..., isInsert=true) executes.
func SeedUpsertFilter(doc Document, f Filter) {
	if f.IsEmpty() {
		return
	}
	switch f.Op {
	case OpEq:
		if f.Field != "" {
			SetPath(doc, f.Field, f.Value)
		}
	case OpAnd:
		for _, child := range f.Children {
			SeedUpsertFilter(doc, child)
		}
	}
}

// ApplyMutation applies m in-place onto doc. Returns true if doc changed.
func ApplyMutation(doc Document, m Mutation, isInsert bool) (bool, error) {
	before, _ := MarshalCanonicalJSON(doc)
	for _, step := range m.Steps {
		if step.Field == "" {
			return false, fmt.Errorf("%w: mutation step missing field", ErrInvalidQuery)
		}
		switch step.Op {
		case MutSet:
			SetPath(doc, step.Field, step.Value)
		case MutSetOnInsert:
			if isInsert {
				SetPath(doc, step.Field, step.Value)
			}
		case MutUnset:
			UnsetPath(doc, step.Field)
		case MutInc:
			cur, exists := ExtractPath(doc, step.Field)
			if !exists || cur == nil {
				SetPath(doc, step.Field, step.Value)
				continue
			}
			if ci, cok := asExactInt(cur); cok {
				if di, dok := asExactInt(step.Value); dok {
					SetPath(doc, step.Field, ci+di)
					continue
				}
			}
			cf, cok := asFloat(cur)
			df, dok := asFloat(step.Value)
			if !cok || !dok {
				return false, fmt.Errorf("%w: cannot increment non-numeric field %q", ErrInvalidQuery, step.Field)
			}
			SetPath(doc, step.Field, cf+df)
		case MutMax:
			cand := canonicalizeScalarOrComposite(step.Value)
			cur, exists := ExtractPath(doc, step.Field)
			if !exists || cur == nil {
				SetPath(doc, step.Field, cand)
				continue
			}
			if c, ok := CompareValues(cand, cur); ok && c > 0 {
				SetPath(doc, step.Field, cand)
			}
		case MutMin:
			cand := canonicalizeScalarOrComposite(step.Value)
			cur, exists := ExtractPath(doc, step.Field)
			if !exists || cur == nil {
				SetPath(doc, step.Field, cand)
				continue
			}
			if c, ok := CompareValues(cand, cur); ok && c < 0 {
				SetPath(doc, step.Field, cand)
			}
		case MutPush:
			cur, exists := ExtractPath(doc, step.Field)
			var arr []any
			if exists && cur != nil {
				sl, ok := coerceSlice(cur)
				if !ok {
					return false, fmt.Errorf("%w: cannot push onto non-array field %q", ErrInvalidQuery, step.Field)
				}
				arr = append(arr, sl...)
			}
			for _, v := range step.Values {
				arr = append(arr, canonicalizeScalarOrComposite(v))
			}
			if step.SliceLimit > 0 && len(arr) > step.SliceLimit {
				arr = arr[:step.SliceLimit]
			} else if step.SliceLimit < 0 && len(arr) > -step.SliceLimit {
				arr = arr[len(arr)+step.SliceLimit:]
			}
			SetPath(doc, step.Field, arr)
		case MutAddToSet:
			cur, exists := ExtractPath(doc, step.Field)
			var arr []any
			if exists && cur != nil {
				sl, ok := coerceSlice(cur)
				if !ok {
					return false, fmt.Errorf("%w: cannot addToSet on non-array field %q", ErrInvalidQuery, step.Field)
				}
				arr = append(arr, sl...)
			}
			for _, v := range step.Values {
				cand := canonicalizeScalarOrComposite(v)
				dup := false
				for _, old := range arr {
					if EqualValues(old, cand) {
						dup = true
						break
					}
				}
				if !dup {
					arr = append(arr, cand)
				}
			}
			SetPath(doc, step.Field, arr)
		case MutPull:
			cur, exists := ExtractPath(doc, step.Field)
			if !exists || cur == nil {
				continue
			}
			sl, ok := coerceSlice(cur)
			if !ok {
				return false, fmt.Errorf("%w: cannot pull from non-array field %q", ErrInvalidQuery, step.Field)
			}
			target := canonicalizeScalarOrComposite(step.Value)
			kept := make([]any, 0, len(sl))
			for _, elem := range sl {
				if !EqualValues(elem, target) {
					kept = append(kept, elem)
				}
			}
			SetPath(doc, step.Field, kept)
		case MutPullFilter:
			if step.SubFilter == nil {
				continue
			}
			cur, exists := ExtractPath(doc, step.Field)
			if !exists || cur == nil {
				continue
			}
			sl, ok := coerceSlice(cur)
			if !ok {
				return false, fmt.Errorf("%w: cannot pullFilter from non-array field %q", ErrInvalidQuery, step.Field)
			}
			kept := make([]any, 0, len(sl))
			for _, elem := range sl {
				var matched bool
				var err error
				if m, isMap := coerceMap(elem); isMap {
					matched, err = MatchFilter(Document(m), *step.SubFilter)
				} else {
					matched, err = MatchFilter(Document{"": elem}, *step.SubFilter)
				}
				if err != nil {
					return false, err
				}
				if !matched {
					kept = append(kept, elem)
				}
			}
			SetPath(doc, step.Field, kept)
		default:
			return false, fmt.Errorf("%w: unknown mutation op %q", ErrInvalidQuery, step.Op)
		}
	}
	after, _ := MarshalCanonicalJSON(doc)
	return string(before) != string(after), nil
}

// SortDocs sorts docs in-place using deterministic field ordering.
func SortDocs(docs []Document, sortFields []SortField) {
	if len(sortFields) == 0 || len(docs) <= 1 {
		return
	}
	slices.SortStableFunc(docs, func(a, b Document) int {
		for _, sf := range sortFields {
			va, _ := ExtractPath(a, sf.Field)
			vb, _ := ExtractPath(b, sf.Field)
			c, ok := CompareValues(va, vb)
			if !ok {
				c = strings.Compare(fmt.Sprint(va), fmt.Sprint(vb))
			}
			if c != 0 {
				if sf.Desc {
					return -c
				}
				return c
			}
		}
		return 0
	})
}

// ProjectDoc keeps only requested fields (plus "_id") when projection is non-empty.
func ProjectDoc(doc Document, projection []string) Document {
	if len(projection) == 0 {
		return CloneDoc(doc)
	}
	out := Document{}
	if id, ok := doc["_id"]; ok {
		out["_id"] = cloneAny(id)
	}
	for _, path := range projection {
		if val, ok := ExtractPath(doc, path); ok {
			SetPath(out, path, cloneAny(val))
		}
	}
	return out
}

// EvaluateGroupQuery executes an engine-neutral GroupQuery over matched source documents.
func EvaluateGroupQuery(docs []Document, req GroupQuery) ([]Document, error) {
	working := make([]Document, 0, len(docs))
	for _, d := range docs {
		ok, err := MatchFilter(d, req.Match)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		if req.UnwindPath == "" {
			working = append(working, d)
			continue
		}
		raw, found := ExtractPath(d, req.UnwindPath)
		if !found || raw == nil {
			continue
		}
		sl, isSlice := coerceSlice(raw)
		if !isSlice {
			cp := CloneDoc(d)
			if ok2, err := MatchFilter(cp, req.PostMatch); err != nil {
				return nil, err
			} else if ok2 {
				working = append(working, cp)
			}
			continue
		}
		for _, elem := range sl {
			cp := CloneDoc(d)
			SetPath(cp, req.UnwindPath, elem)
			if ok2, err := MatchFilter(cp, req.PostMatch); err != nil {
				return nil, err
			} else if ok2 {
				working = append(working, cp)
			}
		}
	}

	type accState struct {
		keys    map[string]any
		count   int64
		sumsI   map[string]int64
		sumsF   map[string]float64
		isFloat map[string]bool
		counts  map[string]int64
		mins    map[string]any
		maxs    map[string]any
	}
	groups := map[string]*accState{}
	order := []string{}

	for _, d := range working {
		keyVals := make([]any, len(req.GroupBy))
		keyMap := make(map[string]any, len(req.GroupBy))
		for i, gf := range req.GroupBy {
			v, _ := ExtractPath(d, gf)
			keyVals[i] = v
			keyMap[gf] = v
		}
		keyBytes, _ := json.Marshal(normalizeForJSON(keyVals))
		gk := string(keyBytes)
		st, exists := groups[gk]
		if !exists {
			st = &accState{
				keys:    keyMap,
				sumsI:   map[string]int64{},
				sumsF:   map[string]float64{},
				isFloat: map[string]bool{},
				counts:  map[string]int64{},
				mins:    map[string]any{},
				maxs:    map[string]any{},
			}
			groups[gk] = st
			order = append(order, gk)
		}
		st.count++
		for _, m := range req.Metrics {
			switch m.Func {
			case AggCount:
				// tracked in st.count
			case AggSum, AggAvg:
				v, ok := ExtractPath(d, m.Field)
				if !ok || v == nil {
					continue
				}
				st.counts[m.As]++
				if iv, isInt := asExactInt(v); isInt && !st.isFloat[m.As] {
					st.sumsI[m.As] += iv
				} else if fv, isF := asFloat(v); isF {
					if !st.isFloat[m.As] {
						st.sumsF[m.As] = float64(st.sumsI[m.As])
						st.isFloat[m.As] = true
					}
					st.sumsF[m.As] += fv
				}
			case AggMin:
				v, ok := ExtractPath(d, m.Field)
				if !ok || v == nil {
					continue
				}
				old, has := st.mins[m.As]
				if !has {
					st.mins[m.As] = v
				} else if c, comp := CompareValues(v, old); comp && c < 0 {
					st.mins[m.As] = v
				}
			case AggMax:
				v, ok := ExtractPath(d, m.Field)
				if !ok || v == nil {
					continue
				}
				old, has := st.maxs[m.As]
				if !has {
					st.maxs[m.As] = v
				} else if c, comp := CompareValues(v, old); comp && c > 0 {
					st.maxs[m.As] = v
				}
			}
		}
	}

	out := make([]Document, 0, len(order))
	for _, gk := range order {
		st := groups[gk]
		row := Document{}
		for gf, val := range st.keys {
			SetPath(row, gf, val)
		}
		// Expose canonical "_id" when grouping by a single key for ergonomic decoding.
		if len(req.GroupBy) == 1 {
			row["_id"] = st.keys[req.GroupBy[0]]
		}
		for _, m := range req.Metrics {
			switch m.Func {
			case AggCount:
				row[m.As] = st.count
			case AggSum:
				if st.isFloat[m.As] {
					row[m.As] = st.sumsF[m.As]
				} else {
					row[m.As] = st.sumsI[m.As]
				}
			case AggAvg:
				cnt := st.counts[m.As]
				if cnt == 0 {
					row[m.As] = float64(0)
				} else if st.isFloat[m.As] {
					row[m.As] = st.sumsF[m.As] / float64(cnt)
				} else {
					row[m.As] = float64(st.sumsI[m.As]) / float64(cnt)
				}
			case AggMin:
				row[m.As] = st.mins[m.As]
			case AggMax:
				row[m.As] = st.maxs[m.As]
			}
		}
		if ok, err := MatchFilter(row, req.Having); err != nil {
			return nil, err
		} else if !ok {
			continue
		}
		out = append(out, row)
	}

	SortDocs(out, req.Sort)
	if req.Skip > 0 {
		if int(req.Skip) >= len(out) {
			return nil, nil
		}
		out = out[req.Skip:]
	}
	if req.Limit > 0 && int(req.Limit) < len(out) {
		out = out[:req.Limit]
	}
	return out, nil
}
