// Package schemas collects declarative namespace schemas, enforces Tier 0 local-key locks,
// validates submitted values, encrypts/decrypts sensitive fields, and masks read responses.
package schemas

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	ctrlcrypto "github.com/reina0721/dokidoki/backend/extensions/system/controlconfig/internal/crypto"
)

// RedactedSentinel masks sensitive field values in admin read responses.
const RedactedSentinel = "********"

// ValidNamespace reports whether ns is a safe lowercase dotted namespace identifier.
func ValidNamespace(ns string) bool {
	if len(ns) == 0 || len(ns) > 64 {
		return false
	}
	if ns[0] < 'a' || ns[0] > 'z' {
		return false
	}
	prevDot := false
	for i := 0; i < len(ns); i++ {
		c := ns[i]
		isAlpha := c >= 'a' && c <= 'z'
		isDigit := c >= '0' && c <= '9'
		if isAlpha || isDigit || c == '_' || c == '-' {
			prevDot = false
			continue
		}
		if c == '.' && !prevDot && i < len(ns)-1 {
			prevDot = true
			continue
		}
		return false
	}
	return true
}

// ValidFlagKey reports whether key is a safe lowercase feature flag identifier.
func ValidFlagKey(key string) bool {
	if len(key) == 0 || len(key) > 64 {
		return false
	}
	if key[0] < 'a' || key[0] > 'z' {
		return false
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '_' && c != '-' && c != '.' {
			return false
		}
	}
	return !strings.HasSuffix(key, ".")
}

// Collection gathers declarative namespace schemas contributed via slot "runtimecfg.schemas@1".
type Collection struct {
	seen  map[string]bool
	items []runtimecfg.SchemaSpec
}

func NewCollection() *Collection {
	return &Collection{seen: map[string]bool{}}
}

func (*Collection) Namespace(spec runtimecfg.SchemaSpec) string {
	return spec.Namespace
}

func (c *Collection) AddSchema(spec runtimecfg.SchemaSpec) error {
	if !ValidNamespace(spec.Namespace) {
		return fmt.Errorf("invalid runtimecfg schema namespace %q", spec.Namespace)
	}
	if c.seen[spec.Namespace] {
		return fmt.Errorf("duplicate runtimecfg schema namespace %q", spec.Namespace)
	}
	fieldSeen := make(map[string]bool, len(spec.Fields))
	for _, f := range spec.Fields {
		if strings.TrimSpace(f.Key) == "" {
			return fmt.Errorf("schema %q contains empty field key", spec.Namespace)
		}
		if fieldSeen[f.Key] {
			return fmt.Errorf("schema %q contains duplicate field %q", spec.Namespace, f.Key)
		}
		if !validFieldType(f.Type) {
			return fmt.Errorf("schema %q field %q has unsupported type %q", spec.Namespace, f.Key, f.Type)
		}
		fieldSeen[f.Key] = true
	}
	c.seen[spec.Namespace] = true
	c.items = append(c.items, cloneSchema(spec))
	return nil
}

// Snapshot returns all registered schemas enriched with Tier 0 local-key locks and effective ReloadMode.
func (c *Collection) Snapshot(policy configport.LocalKeyPolicy) []runtimecfg.SchemaSpec {
	out := make([]runtimecfg.SchemaSpec, 0, len(c.items)+1)
	hasSecurityHeaders := false
	if c != nil {
		for _, item := range c.items {
			if item.Namespace == "security.headers" {
				hasSecurityHeaders = true
			}
			out = append(out, enrichSchema(item, policy))
		}
	}
	if !hasSecurityHeaders {
		out = append(out, enrichSchema(DefaultSecurityHeadersSchema(), policy))
	}
	slices.SortFunc(out, func(a, b runtimecfg.SchemaSpec) int {
		return strings.Compare(a.Namespace, b.Namespace)
	})
	return out
}

// Lookup returns one enriched schema spec by namespace.
func (c *Collection) Lookup(namespace string, policy configport.LocalKeyPolicy) (runtimecfg.SchemaSpec, bool) {
	if c != nil {
		for _, item := range c.items {
			if item.Namespace == namespace {
				return enrichSchema(item, policy), true
			}
		}
	}
	if namespace == "security.headers" {
		return enrichSchema(DefaultSecurityHeadersSchema(), policy), true
	}
	return runtimecfg.SchemaSpec{}, false
}

func enrichSchema(spec runtimecfg.SchemaSpec, policy configport.LocalKeyPolicy) runtimecfg.SchemaSpec {
	cp := cloneSchema(spec)
	for i := range cp.Fields {
		if policy.IsLocked(cp.Namespace, cp.Fields[i].Key) {
			cp.Fields[i].LockedLocal = true
		}
		cp.Fields[i].ReloadMode = cp.Fields[i].EffectiveReloadMode()
		cp.Fields[i].HotReload = cp.Fields[i].ReloadMode == runtimecfg.ReloadHot
	}
	return cp
}

// DefaultSecurityHeadersSchema declares the built-in schema for "security.headers".
func DefaultSecurityHeadersSchema() runtimecfg.SchemaSpec {
	return runtimecfg.SchemaSpec{
		Namespace: "security.headers",
		Owner:     "system.controlconfig",
		Fields: []runtimecfg.FieldSpec{
			{Key: "enabled", Type: runtimecfg.TypeBool, Default: true, HotReload: true, ReloadMode: runtimecfg.ReloadHot, DescriptionKey: "security.headers.enabled"},
			{Key: "hsts", Type: runtimecfg.TypeString, Default: "max-age=31536000; includeSubDomains", HotReload: true, ReloadMode: runtimecfg.ReloadHot, DescriptionKey: "security.headers.hsts"},
			{Key: "frameOptions", Type: runtimecfg.TypeString, Default: "DENY", Enum: []string{"DENY", "SAMEORIGIN", ""}, HotReload: true, ReloadMode: runtimecfg.ReloadHot, DescriptionKey: "security.headers.frame_options"},
			{Key: "referrerPolicy", Type: runtimecfg.TypeString, Default: "strict-origin-when-cross-origin", HotReload: true, ReloadMode: runtimecfg.ReloadHot, DescriptionKey: "security.headers.referrer_policy"},
			{Key: "permissionsPolicy", Type: runtimecfg.TypeString, Default: "camera=(), microphone=(), geolocation=()", HotReload: true, ReloadMode: runtimecfg.ReloadHot, DescriptionKey: "security.headers.permissions_policy"},
		},
	}
}

// DefaultValues builds the default map from a SchemaSpec.
func DefaultValues(spec runtimecfg.SchemaSpec) map[string]any {
	out := make(map[string]any, len(spec.Fields))
	for _, f := range spec.Fields {
		out[f.Key] = f.Default
	}
	return out
}

// ValidateAndSeal validates submitted values against spec & local-key lock policy,
// preserves unchanged redacted sensitive values, seals sensitive strings via box,
// and reports the aggregate ReloadMode for the mutation.
func ValidateAndSeal(
	spec runtimecfg.SchemaSpec,
	incoming map[string]any,
	existing map[string]any,
	policy configport.LocalKeyPolicy,
	box *ctrlcrypto.Box,
) (map[string]any, runtimecfg.ReloadMode, []runtimecfg.ValidationIssue, error) {
	if incoming == nil {
		return nil, runtimecfg.ReloadHot, []runtimecfg.ValidationIssue{{
			Field: "values",
			Code:  "validation.required",
		}}, nil
	}
	fieldMap := make(map[string]runtimecfg.FieldSpec, len(spec.Fields))
	for _, f := range spec.Fields {
		fieldMap[f.Key] = f
	}
	var issues []runtimecfg.ValidationIssue
	normalized := make(map[string]any, len(incoming))
	keys := make([]string, 0, len(incoming))
	for k := range incoming {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	reloadMode := runtimecfg.ReloadHot
	for _, k := range keys {
		rawVal := incoming[k]
		fieldSpec, ok := fieldMap[k]
		if !ok {
			issues = append(issues, runtimecfg.ValidationIssue{
				Field: "values." + k,
				Code:  "validation.unknown_field",
			})
			continue
		}
		if fieldSpec.LockedLocal || policy.IsLocked(spec.Namespace, k) {
			return nil, runtimecfg.ReloadBootstrapOnly, nil, fmt.Errorf("%w: %s.%s", runtimecfg.ErrFieldLockedLocal, spec.Namespace, k)
		}
		if fieldSpec.EffectiveReloadMode() == runtimecfg.ReloadRestartRequired {
			reloadMode = runtimecfg.ReloadRestartRequired
		}
		if fieldSpec.Sensitive {
			if s, ok := rawVal.(string); ok && s == RedactedSentinel {
				if prev, exists := existing[k]; exists {
					normalized[k] = prev
				}
				continue
			}
		}
		val, issue := validateFieldValue(fieldSpec, rawVal)
		if issue != nil {
			issues = append(issues, *issue)
			continue
		}
		if fieldSpec.Sensitive {
			if s, ok := val.(string); ok && s != "" {
				if box == nil || !box.Enabled() {
					return nil, reloadMode, nil, ctrlcrypto.ErrMissingMasterKey
				}
				sealed, err := box.Encrypt(spec.Namespace, k, s)
				if err != nil {
					return nil, reloadMode, nil, err
				}
				val = sealed
			}
		}
		normalized[k] = val
	}
	if len(issues) > 0 {
		return nil, reloadMode, issues, nil
	}
	return normalized, reloadMode, nil, nil
}

// ValidateAndRestoreSealed validates a raw persisted (ciphertext-sealed) namespace snapshot
// against spec, verifies that all encrypted sensitive values can be opened by box, preserves
// locally locked fields from existing, and returns normalized sealed values ready for storage.
func ValidateAndRestoreSealed(
	spec runtimecfg.SchemaSpec,
	incoming map[string]any,
	existing map[string]any,
	policy configport.LocalKeyPolicy,
	box *ctrlcrypto.Box,
) (map[string]any, runtimecfg.ReloadMode, error) {
	if incoming == nil {
		return nil, runtimecfg.ReloadHot, runtimecfg.ErrInvalidInput
	}
	normalized := make(map[string]any, len(spec.Fields))
	reloadMode := runtimecfg.ReloadHot
	var issues []runtimecfg.ValidationIssue

	for _, f := range spec.Fields {
		if f.LockedLocal || policy.IsLocked(spec.Namespace, f.Key) {
			if prev, hasPrev := existing[f.Key]; hasPrev {
				normalized[f.Key] = prev
			}
			continue
		}
		rawVal, present := incoming[f.Key]
		if !present {
			continue
		}
		if f.EffectiveReloadMode() == runtimecfg.ReloadRestartRequired {
			reloadMode = runtimecfg.ReloadRestartRequired
		}
		if f.Sensitive {
			if rawVal == nil {
				normalized[f.Key] = ""
				continue
			}
			s, ok := rawVal.(string)
			if !ok {
				issues = append(issues, runtimecfg.ValidationIssue{
					Field: "values." + f.Key,
					Code:  "validation.invalid_type",
				})
				continue
			}
			if s == RedactedSentinel {
				return nil, reloadMode, fmt.Errorf("%w: cannot restore redacted sentinel for %s.%s", runtimecfg.ErrInvalidInput, spec.Namespace, f.Key)
			}
			if s == "" {
				normalized[f.Key] = ""
				continue
			}
			if box == nil || !box.Enabled() {
				return nil, reloadMode, ctrlcrypto.ErrMissingMasterKey
			}
			if ctrlcrypto.IsEncrypted(s) {
				if _, err := box.Decrypt(spec.Namespace, f.Key, s); err != nil {
					return nil, reloadMode, fmt.Errorf("decrypt sealed backup field %s.%s: %w", spec.Namespace, f.Key, err)
				}
				normalized[f.Key] = s
			} else {
				sealed, err := box.Encrypt(spec.Namespace, f.Key, s)
				if err != nil {
					return nil, reloadMode, err
				}
				normalized[f.Key] = sealed
			}
			continue
		}
		val, issue := validateFieldValue(f, rawVal)
		if issue != nil {
			issues = append(issues, *issue)
			continue
		}
		normalized[f.Key] = val
	}
	if len(issues) > 0 {
		return nil, reloadMode, &runtimecfg.ValidationError{Issues: issues}
	}
	return normalized, reloadMode, nil
}

// DecryptValues opens any envelope-encrypted sensitive strings for trusted in-process consumers.
func DecryptValues(spec runtimecfg.SchemaSpec, values map[string]any, box *ctrlcrypto.Box) (map[string]any, error) {
	out := runtimecfg.CloneValues(values)
	if len(out) == 0 {
		return out, nil
	}
	for _, f := range spec.Fields {
		if !f.Sensitive {
			continue
		}
		raw, exists := out[f.Key]
		if !exists || raw == nil {
			continue
		}
		s, ok := raw.(string)
		if !ok || !ctrlcrypto.IsEncrypted(s) {
			continue
		}
		plain, err := box.Decrypt(spec.Namespace, f.Key, s)
		if err != nil {
			return nil, err
		}
		out[f.Key] = plain
	}
	return out, nil
}

// RedactSensitive masks non-empty sensitive fields for admin read responses.
func RedactSensitive(spec runtimecfg.SchemaSpec, values map[string]any) map[string]any {
	out := runtimecfg.CloneValues(values)
	for _, f := range spec.Fields {
		if !f.Sensitive {
			continue
		}
		if v, exists := out[f.Key]; exists && v != nil {
			if s, ok := v.(string); ok && s == "" {
				continue
			}
			out[f.Key] = RedactedSentinel
		}
	}
	return out
}

func validateFieldValue(spec runtimecfg.FieldSpec, raw any) (any, *runtimecfg.ValidationIssue) {
	fieldPath := "values." + spec.Key
	switch spec.Type {
	case runtimecfg.TypeBool:
		b, ok := raw.(bool)
		if !ok {
			return nil, &runtimecfg.ValidationIssue{Field: fieldPath, Code: "validation.invalid_type"}
		}
		return b, nil
	case runtimecfg.TypeInt:
		n, ok := asFloat64(raw)
		if !ok || math.IsNaN(n) || math.IsInf(n, 0) || math.Trunc(n) != n {
			return nil, &runtimecfg.ValidationIssue{Field: fieldPath, Code: "validation.invalid_integer"}
		}
		if issue := checkBounds(fieldPath, n, spec.Min, spec.Max); issue != nil {
			return nil, issue
		}
		return int64(n), nil
	case runtimecfg.TypeFloat:
		n, ok := asFloat64(raw)
		if !ok || math.IsNaN(n) || math.IsInf(n, 0) {
			return nil, &runtimecfg.ValidationIssue{Field: fieldPath, Code: "validation.invalid_number"}
		}
		if issue := checkBounds(fieldPath, n, spec.Min, spec.Max); issue != nil {
			return nil, issue
		}
		return n, nil
	case runtimecfg.TypeString:
		s, ok := raw.(string)
		if !ok {
			return nil, &runtimecfg.ValidationIssue{Field: fieldPath, Code: "validation.invalid_type"}
		}
		if len(spec.Enum) > 0 && !slices.Contains(spec.Enum, s) {
			return nil, &runtimecfg.ValidationIssue{
				Field:  fieldPath,
				Code:   "validation.invalid_enum",
				Params: map[string]any{"allowed": spec.Enum},
			}
		}
		return s, nil
	case runtimecfg.TypeDuration:
		s, ok := raw.(string)
		if !ok {
			return nil, &runtimecfg.ValidationIssue{Field: fieldPath, Code: "validation.invalid_type"}
		}
		if _, err := time.ParseDuration(s); err != nil {
			return nil, &runtimecfg.ValidationIssue{Field: fieldPath, Code: "validation.invalid_duration"}
		}
		return s, nil
	case runtimecfg.TypeStringList:
		list, err := asStringList(raw)
		if err != nil {
			return nil, &runtimecfg.ValidationIssue{Field: fieldPath, Code: "validation.invalid_type"}
		}
		return list, nil
	case runtimecfg.TypeJSON:
		return raw, nil
	default:
		return nil, &runtimecfg.ValidationIssue{Field: fieldPath, Code: "validation.invalid_type"}
	}
}

func checkBounds(fieldPath string, n float64, minVal, maxVal *float64) *runtimecfg.ValidationIssue {
	if minVal != nil && n < *minVal {
		return &runtimecfg.ValidationIssue{
			Field:  fieldPath,
			Code:   "validation.out_of_range",
			Params: map[string]any{"min": *minVal},
		}
	}
	if maxVal != nil && n > *maxVal {
		return &runtimecfg.ValidationIssue{
			Field:  fieldPath,
			Code:   "validation.out_of_range",
			Params: map[string]any{"max": *maxVal},
		}
	}
	return nil
}

func asFloat64(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case int32:
		return float64(x), true
	default:
		return 0, false
	}
}

func asStringList(v any) ([]string, error) {
	switch arr := v.(type) {
	case []string:
		return slices.Clone(arr), nil
	case []any:
		out := make([]string, 0, len(arr))
		for _, item := range arr {
			s, ok := item.(string)
			if !ok {
				return nil, errors.New("non-string element")
			}
			out = append(out, s)
		}
		return out, nil
	default:
		return nil, errors.New("not a string array")
	}
}

func validFieldType(t runtimecfg.FieldType) bool {
	switch t {
	case runtimecfg.TypeBool, runtimecfg.TypeInt, runtimecfg.TypeFloat,
		runtimecfg.TypeString, runtimecfg.TypeDuration, runtimecfg.TypeStringList, runtimecfg.TypeJSON:
		return true
	default:
		return false
	}
}

func cloneSchema(spec runtimecfg.SchemaSpec) runtimecfg.SchemaSpec {
	cp := runtimecfg.SchemaSpec{
		Namespace: spec.Namespace,
		Owner:     spec.Owner,
		Fields:    make([]runtimecfg.FieldSpec, len(spec.Fields)),
	}
	for i, f := range spec.Fields {
		fc := f
		if f.Min != nil {
			m := *f.Min
			fc.Min = &m
		}
		if f.Max != nil {
			m := *f.Max
			fc.Max = &m
		}
		if len(f.Enum) > 0 {
			fc.Enum = slices.Clone(f.Enum)
		}
		cp.Fields[i] = fc
	}
	return cp
}
