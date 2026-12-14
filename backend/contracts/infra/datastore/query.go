package datastore

import (
	"slices"
	"time"
)

// CmpOp identifies an engine-neutral scalar or field-to-field comparison operator.
type CmpOp string

const (
	OpEq        CmpOp = "eq"
	OpNe        CmpOp = "ne"
	OpGt        CmpOp = "gt"
	OpGte       CmpOp = "gte"
	OpLt        CmpOp = "lt"
	OpLte       CmpOp = "lte"
	OpIn        CmpOp = "in"
	OpNin       CmpOp = "nin"
	OpExists    CmpOp = "exists"
	OpContains  CmpOp = "contains"
	OpPrefix    CmpOp = "prefix"
	OpRegex     CmpOp = "regex"
	OpElemMatch CmpOp = "elem_match"
	OpFieldCmp  CmpOp = "field_cmp"
	OpAnd       CmpOp = "and"
	OpOr        CmpOp = "or"
	OpNot       CmpOp = "not"
)

// Filter is an immutable, engine-neutral predicate tree compiled natively by every driver.
type Filter struct {
	Op              CmpOp
	Field           string
	Value           any
	Values          []any
	RightField      string // for OpFieldCmp
	SubOp           CmpOp  // for OpFieldCmp (eq/ne/gt/gte/lt/lte)
	CaseInsensitive bool
	Sub             *Filter
	Children        []Filter
}

// IsEmpty reports whether f matches all documents.
func (f Filter) IsEmpty() bool {
	return f.Op == "" && len(f.Children) == 0
}

func All() Filter                      { return Filter{} }
func Eq(field string, val any) Filter  { return Filter{Op: OpEq, Field: field, Value: val} }
func Ne(field string, val any) Filter  { return Filter{Op: OpNe, Field: field, Value: val} }
func Gt(field string, val any) Filter  { return Filter{Op: OpGt, Field: field, Value: val} }
func Gte(field string, val any) Filter { return Filter{Op: OpGte, Field: field, Value: val} }
func Lt(field string, val any) Filter  { return Filter{Op: OpLt, Field: field, Value: val} }
func Lte(field string, val any) Filter { return Filter{Op: OpLte, Field: field, Value: val} }
func Exists(field string, exists bool) Filter {
	return Filter{Op: OpExists, Field: field, Value: exists}
}

func In[T any](field string, vals []T) Filter {
	raw := make([]any, len(vals))
	for i, v := range vals {
		raw[i] = v
	}
	return Filter{Op: OpIn, Field: field, Values: raw}
}

func InAny(field string, vals ...any) Filter {
	return Filter{Op: OpIn, Field: field, Values: slices.Clone(vals)}
}

func Nin[T any](field string, vals []T) Filter {
	raw := make([]any, len(vals))
	for i, v := range vals {
		raw[i] = v
	}
	return Filter{Op: OpNin, Field: field, Values: raw}
}

func NinAny(field string, vals ...any) Filter {
	return Filter{Op: OpNin, Field: field, Values: slices.Clone(vals)}
}

func Contains(field, substr string, caseInsensitive bool) Filter {
	return Filter{Op: OpContains, Field: field, Value: substr, CaseInsensitive: caseInsensitive}
}

func Prefix(field, prefix string, caseInsensitive bool) Filter {
	return Filter{Op: OpPrefix, Field: field, Value: prefix, CaseInsensitive: caseInsensitive}
}

func Regex(field, pattern string, caseInsensitive bool) Filter {
	return Filter{Op: OpRegex, Field: field, Value: pattern, CaseInsensitive: caseInsensitive}
}

func ElemMatch(arrayField string, sub Filter) Filter {
	s := sub
	return Filter{Op: OpElemMatch, Field: arrayField, Sub: &s}
}

func FieldCmp(leftField string, op CmpOp, rightField string) Filter {
	return Filter{Op: OpFieldCmp, Field: leftField, SubOp: op, RightField: rightField}
}

func And(filters ...Filter) Filter {
	out := make([]Filter, 0, len(filters))
	for _, f := range filters {
		if f.IsEmpty() {
			continue
		}
		if f.Op == OpAnd {
			out = append(out, f.Children...)
			continue
		}
		out = append(out, f)
	}
	if len(out) == 0 {
		return Filter{}
	}
	if len(out) == 1 {
		return out[0]
	}
	return Filter{Op: OpAnd, Children: out}
}

func Or(filters ...Filter) Filter {
	out := make([]Filter, 0, len(filters))
	for _, f := range filters {
		if f.IsEmpty() {
			continue
		}
		if f.Op == OpOr {
			out = append(out, f.Children...)
			continue
		}
		out = append(out, f)
	}
	if len(out) == 0 {
		return Filter{}
	}
	if len(out) == 1 {
		return out[0]
	}
	return Filter{Op: OpOr, Children: out}
}

func Not(sub Filter) Filter {
	s := sub
	return Filter{Op: OpNot, Sub: &s}
}

// MutOp identifies one atomic document mutation directive.
type MutOp string

const (
	MutSet         MutOp = "set"
	MutSetOnInsert MutOp = "set_on_insert"
	MutUnset       MutOp = "unset"
	MutInc         MutOp = "inc"
	MutMax         MutOp = "max"
	MutMin         MutOp = "min"
	MutPush        MutOp = "push"
	MutAddToSet    MutOp = "add_to_set"
	MutPull        MutOp = "pull"
	MutPullFilter  MutOp = "pull_filter"
)

// MutStep is a single field mutation entry inside Mutation.
type MutStep struct {
	Op         MutOp
	Field      string
	Value      any
	Values     []any
	SliceLimit int // optional cap for MutPush (negative = keep last N, positive = keep first N)
	SubFilter  *Filter
}

// Mutation collects one or more atomic update operations executed together on matched documents.
type Mutation struct {
	Steps []MutStep
}

func NewMutation() Mutation { return Mutation{} }

func (m Mutation) IsEmpty() bool { return len(m.Steps) == 0 }

func (m Mutation) Set(field string, val any) Mutation {
	m.Steps = append(m.Steps, MutStep{Op: MutSet, Field: field, Value: val})
	return m
}

func (m Mutation) SetOnInsert(field string, val any) Mutation {
	m.Steps = append(m.Steps, MutStep{Op: MutSetOnInsert, Field: field, Value: val})
	return m
}

func (m Mutation) Unset(fields ...string) Mutation {
	for _, f := range fields {
		m.Steps = append(m.Steps, MutStep{Op: MutUnset, Field: f})
	}
	return m
}

func (m Mutation) Inc(field string, delta any) Mutation {
	m.Steps = append(m.Steps, MutStep{Op: MutInc, Field: field, Value: delta})
	return m
}

func (m Mutation) Max(field string, val any) Mutation {
	m.Steps = append(m.Steps, MutStep{Op: MutMax, Field: field, Value: val})
	return m
}

func (m Mutation) Min(field string, val any) Mutation {
	m.Steps = append(m.Steps, MutStep{Op: MutMin, Field: field, Value: val})
	return m
}

func (m Mutation) Push(field string, vals ...any) Mutation {
	m.Steps = append(m.Steps, MutStep{Op: MutPush, Field: field, Values: slices.Clone(vals)})
	return m
}

func (m Mutation) PushCapped(field string, sliceLimit int, vals ...any) Mutation {
	m.Steps = append(m.Steps, MutStep{Op: MutPush, Field: field, Values: slices.Clone(vals), SliceLimit: sliceLimit})
	return m
}

func (m Mutation) AddToSet(field string, vals ...any) Mutation {
	m.Steps = append(m.Steps, MutStep{Op: MutAddToSet, Field: field, Values: slices.Clone(vals)})
	return m
}

func (m Mutation) Pull(field string, val any) Mutation {
	m.Steps = append(m.Steps, MutStep{Op: MutPull, Field: field, Value: val})
	return m
}

func (m Mutation) PullFilter(field string, sub Filter) Mutation {
	s := sub
	m.Steps = append(m.Steps, MutStep{Op: MutPullFilter, Field: field, SubFilter: &s})
	return m
}

func (m Mutation) CurrentTime(field string, now time.Time) Mutation {
	return m.Set(field, now.UTC())
}

// SortField specifies one result ordering key.
type SortField struct {
	Field string
	Desc  bool
}

func Asc(field string) SortField  { return SortField{Field: field, Desc: false} }
func Desc(field string) SortField { return SortField{Field: field, Desc: true} }

// FindOneOptions configures single-document lookup.
type FindOneOptions struct {
	Sort        []SortField
	Projection  []string
	ReadPrimary bool // forces primary node read when read replicas are configured
}

// FindOptions configures multi-document lookup with pagination and sort.
type FindOptions struct {
	Sort        []SortField
	Limit       int64
	Skip        int64
	Projection  []string
	ReadPrimary bool // forces primary node read when read replicas are configured
}

// FindOneAndUpdateOptions configures atomic find-and-modify operations.
type FindOneAndUpdateOptions struct {
	// SkipLocked permits a queue claim to skip rows locked by another worker.
	// Only valid for non-upsert claims. Serial writers may wait for the writer lock.
	SkipLocked  bool
	Sort        []SortField
	Upsert      bool
	ReturnAfter bool
	Projection  []string
}

// UpdateResult reports write counts across drivers.
type UpdateResult struct {
	Matched  int64
	Modified int64
	Upserted int64
}

// BulkOpKind enumerates write commands accepted by BulkWrite.
type BulkOpKind string

const (
	BulkInsert     BulkOpKind = "insert"
	BulkUpdateOne  BulkOpKind = "update_one"
	BulkUpdateMany BulkOpKind = "update_many"
	BulkReplaceOne BulkOpKind = "replace_one"
	BulkDeleteOne  BulkOpKind = "delete_one"
	BulkDeleteMany BulkOpKind = "delete_many"
)

// BulkOp represents one item in a BulkWrite batch.
type BulkOp struct {
	Kind     BulkOpKind
	Filter   Filter
	Mutation Mutation
	Doc      any
	Upsert   bool
}

// BulkResult summarizes batch write counts.
type BulkResult struct {
	Inserted int64
	Matched  int64
	Modified int64
	Upserted int64
	Deleted  int64
}

// AggFunc identifies one rollup accumulator in GroupQuery.
type AggFunc string

const (
	AggCount AggFunc = "count"
	AggSum   AggFunc = "sum"
	AggMin   AggFunc = "min"
	AggMax   AggFunc = "max"
	AggAvg   AggFunc = "avg"
)

// GroupMetric declares one computed output field in a GroupQuery result document.
type GroupMetric struct {
	As    string  // output field name
	Func  AggFunc // count | sum | min | max | avg
	Field string  // input field path (unused for count)
}

// GroupQuery describes an engine-neutral match -> optional array unwind -> group -> having -> sort/limit rollup.
type GroupQuery struct {
	Match      Filter
	UnwindPath string
	PostMatch  Filter // optional match applied after UnwindPath
	GroupBy    []string
	Metrics    []GroupMetric
	Having     Filter
	Sort       []SortField
	Limit      int64
	Skip       int64
}
