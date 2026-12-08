// Package runtimecfg defines vendor-neutral contracts for dynamic console-editable
// runtime configuration namespaces, declarative schema registration, lock-free
// typed configuration snapshots, and runtime feature flag evaluation.
package runtimecfg

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
)

// FieldType constrains the scalar or structured type of a dynamic console setting.
type FieldType string

const (
	TypeBool       FieldType = "bool"
	TypeInt        FieldType = "int"
	TypeFloat      FieldType = "float"
	TypeString     FieldType = "string"
	TypeDuration   FieldType = "duration"
	TypeStringList FieldType = "string_list"
	TypeJSON       FieldType = "json"
)

// ReloadMode declares how mutations to a configuration field take effect across nodes.
type ReloadMode string

const (
	ReloadHot             ReloadMode = "hot_reload"
	ReloadRestartRequired ReloadMode = "restart_required"
	ReloadBootstrapOnly   ReloadMode = "bootstrap_only"
)

// FieldSpec describes one console-editable setting field within a namespace.
type FieldSpec struct {
	Key            string     `json:"key"`
	Type           FieldType  `json:"type"`
	Default        any        `json:"default"`
	Min            *float64   `json:"min,omitempty"`
	Max            *float64   `json:"max,omitempty"`
	Enum           []string   `json:"enum,omitempty"`
	Sensitive      bool       `json:"sensitive,omitempty"`
	HotReload      bool       `json:"hotReload"`
	ReloadMode     ReloadMode `json:"reloadMode,omitempty"`
	Group          string     `json:"group,omitempty"`
	LockedLocal    bool       `json:"lockedLocal,omitempty"`
	DescriptionKey string     `json:"descriptionKey,omitempty"`
}

// EffectiveReloadMode normalizes ReloadMode from either explicit ReloadMode or legacy HotReload.
func (f FieldSpec) EffectiveReloadMode() ReloadMode {
	if f.LockedLocal || f.ReloadMode == ReloadBootstrapOnly {
		return ReloadBootstrapOnly
	}
	if f.ReloadMode != "" {
		return f.ReloadMode
	}
	if f.HotReload {
		return ReloadHot
	}
	return ReloadRestartRequired
}

// SchemaSpec is contributed passively by extensions to slot "runtimecfg.schemas@1"
// so the control plane and admin console can validate edits and render dynamic forms.
type SchemaSpec struct {
	Namespace string      `json:"namespace"`
	Owner     string      `json:"owner"`
	Fields    []FieldSpec `json:"fields"`
}

// SchemaSink collects namespace schemas during assembly.
type SchemaSink interface {
	AddSchema(SchemaSpec) error
}

// Reader reads dynamic configuration namespaces with bounded caching.
type Reader interface {
	GetRaw(ctx context.Context, namespace string) (raw []byte, version int64, found bool, err error)
}

// RawSnapshot holds the latest decrypted JSON document for a single namespace
// and pushes atomic updates whenever the cluster sync watermark advances.
type RawSnapshot interface {
	Raw() (raw []byte, version int64)
	WatchRaw(fn func(raw []byte, version int64)) (unsubscribe func())
}

// CheckedRawSnapshot supports subscribers whose successful application is a
// prerequisite for publishing a new snapshot and confirming the change sequence.
// Callbacks must tolerate retries and must not reenter configuration mutations.
type CheckedRawSnapshot interface {
	RawSnapshot
	WatchRawChecked(fn func(context.Context, []byte, int64) error) (unsubscribe func())
}

// SnapshotProvider is an optional capability implemented by dynamic configuration
// engines that maintain live in-memory atomic snapshots synchronized across replicas.
type SnapshotProvider interface {
	Reader
	SubscribeNamespace(namespace string) RawSnapshot
}

// Snapshot provides lock-free O(1) read access to an extension's typed dynamic configuration.
type Snapshot[T any] interface {
	Get() T
	Version() int64
	Watch(fn func(prev, next T)) (unsubscribe func())
}

type typedState[T any] struct {
	value   T
	version int64
}

type typedSnapshot[T any] struct {
	defaults T
	current  atomic.Pointer[typedState[T]]
	unsub    func()

	mu       sync.Mutex
	nextID   uint64
	watchers map[uint64]func(prev, next T)
}

// NewSnapshot binds a lock-free typed Snapshot[T] for namespace over reader.
// When reader implements SnapshotProvider, updates are pushed automatically on
// cluster watermark convergence; otherwise it falls back safely to defaults.
func NewSnapshot[T any](reader Reader, namespace string, defaults T) Snapshot[T] {
	s := &typedSnapshot[T]{
		defaults: defaults,
		watchers: map[uint64]func(prev, next T){},
	}
	s.current.Store(&typedState[T]{value: defaults, version: 0})
	if sp, ok := reader.(SnapshotProvider); ok && sp != nil && namespace != "" {
		rawSnap := sp.SubscribeNamespace(namespace)
		if rawSnap != nil {
			initial := s.current.Load()
			s.unsub = rawSnap.WatchRaw(func(raw []byte, ver int64) {
				s.applyRaw(raw, ver)
			})
			// A publication during Raw takes precedence over its earlier result.
			if raw, ver := rawSnap.Raw(); len(raw) > 0 {
				next := defaults
				if err := json.Unmarshal(raw, &next); err == nil {
					s.current.CompareAndSwap(initial, &typedState[T]{value: next, version: ver})
				}
			}
		}
	}
	return s
}

func (s *typedSnapshot[T]) applyRaw(raw []byte, version int64) {
	nextVal := s.defaults
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &nextVal); err != nil {
			return
		}
	}
	prev := s.current.Swap(&typedState[T]{value: nextVal, version: version})
	var prevVal T
	if prev != nil {
		prevVal = prev.value
	}
	s.mu.Lock()
	callbacks := make([]func(prev, next T), 0, len(s.watchers))
	for _, fn := range s.watchers {
		callbacks = append(callbacks, fn)
	}
	s.mu.Unlock()
	for _, fn := range callbacks {
		fn(prevVal, nextVal)
	}
}

func (s *typedSnapshot[T]) Get() T {
	st := s.current.Load()
	if st == nil {
		return s.defaults
	}
	return st.value
}

func (s *typedSnapshot[T]) Version() int64 {
	st := s.current.Load()
	if st == nil {
		return 0
	}
	return st.version
}

func (s *typedSnapshot[T]) Watch(fn func(prev, next T)) func() {
	if fn == nil {
		return func() {}
	}
	s.mu.Lock()
	s.nextID++
	id := s.nextID
	s.watchers[id] = fn
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		delete(s.watchers, id)
		s.mu.Unlock()
	}
}

// Load overlays the persisted JSON document for namespace onto defaults.
// When r is nil or the namespace has no persisted overrides, defaults are returned unchanged.
func Load[T any](ctx context.Context, r Reader, namespace string, defaults T) (T, int64, error) {
	if r == nil || namespace == "" {
		return defaults, 0, nil
	}
	raw, version, found, err := r.GetRaw(ctx, namespace)
	if err != nil || !found || len(raw) == 0 {
		return defaults, version, err
	}
	out := defaults
	if err := json.Unmarshal(raw, &out); err != nil {
		return defaults, version, err
	}
	return out, version, nil
}

// FlagSubject identifies the evaluation target for a runtime feature flag.
type FlagSubject struct {
	AccountID string
	UID       int64
	Roles     []string
	Anonymous bool
}

// FlagResult captures the deterministic evaluation result for a feature flag.
type FlagResult struct {
	Key          string `json:"key"`
	Enabled      bool   `json:"enabled"`
	Reason       string `json:"reason"`
	KillSwitched bool   `json:"killSwitched,omitempty"`
	Variant      string `json:"variant,omitempty"`
}

// FlagEvaluator evaluates runtime feature flags by UID/account hash rollout,
// role match, explicit allow/deny list, or emergency kill-switch.
type FlagEvaluator interface {
	Evaluate(ctx context.Context, key string, subject FlagSubject) (FlagResult, error)
}

// IsEnabled is a nil-safe helper returning the flag decision or defaultEnabled on absence/error.
func IsEnabled(ctx context.Context, eval FlagEvaluator, key string, subject FlagSubject, defaultEnabled bool) bool {
	if eval == nil || key == "" {
		return defaultEnabled
	}
	res, err := eval.Evaluate(ctx, key, subject)
	if err != nil || res.Reason == "not_found" {
		return defaultEnabled
	}
	return res.Enabled
}
