// Package storage defines vendor-neutral multi-store topology contracts,
// logical-to-physical slot routing, engine capability classification, and
// aggregated readiness probes.
package storage

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
)

// EngineKind classifies a storage backend by its data model and access pattern.
type EngineKind string

const (
	KindRelational EngineKind = "relational"
	KindDocument   EngineKind = "document"
	KindBlob       EngineKind = "blob"
	KindEphemeral  EngineKind = "ephemeral"
)

// Locality distinguishes single-node embedded files from network-shared cluster stores.
type Locality string

const (
	LocalityEmbeddedLocal Locality = "embedded_local"
	LocalityNetworkShared Locality = "network_shared"
)

// ClusterMode declares whether the process operates as a single node or a stateless multi-replica cluster.
type ClusterMode string

const (
	ClusterSingleNode  ClusterMode = "single_node"
	ClusterStatelessHA ClusterMode = "stateless_ha"
)

// Logical infrastructure storage roles.
const (
	RoleConfig  = "config"
	RoleAudit   = "audit"
	RoleJobs    = "jobs"
	RoleBlob    = "blob"
	RoleCache   = "cache"
	RolePubSub  = "pubsub"
	RoleDefault = "default"
)

var (
	ErrStoreNotFound       = errors.New("storage endpoint not found")
	ErrSlotUnbound         = errors.New("storage slot is not bound")
	ErrEngineIncompatible  = errors.New("bound storage engine kind is incompatible with consumer")
	ErrClusterLocalStore   = errors.New("stateless_ha cluster mode forbids embedded_local store for shared role")
	ErrInvalidStorageState = errors.New("invalid storage topology configuration")
)

// Endpoint describes one named physical store instance declared in Tier 0 bootstrap ([store.<id>]).
type Endpoint struct {
	ID          string            `json:"id"`
	Driver      string            `json:"driver"`
	Kind        EngineKind        `json:"kind"`
	Locality    Locality          `json:"locality"`
	URI         string            `json:"uri,omitempty"`
	Path        string            `json:"path,omitempty"`
	Database    string            `json:"database,omitempty"`
	Username    string            `json:"username,omitempty"`
	Password    string            `json:"password,omitempty"`
	TLSCA       string            `json:"tlsCa,omitempty"`
	TLSCert     string            `json:"tlsCert,omitempty"`
	TLSKey      string            `json:"tlsKey,omitempty"`
	MaxPoolSize uint64            `json:"maxPoolSize,omitempty"`
	Timeout     string            `json:"timeout,omitempty"`
	Options     map[string]string `json:"options,omitempty"`
}

// Clone returns an isolated deep copy of e.
func (e Endpoint) Clone() Endpoint {
	out := e
	if e.Options != nil {
		out.Options = maps.Clone(e.Options)
	}
	return out
}

// Bindings maps logical roles, domain groups, and extension manifests to physical store IDs ([storage]).
type Bindings struct {
	Config     string            `json:"config"`
	Audit      string            `json:"audit,omitempty"`
	Jobs       string            `json:"jobs,omitempty"`
	Blob       string            `json:"blob,omitempty"`
	Cache      string            `json:"cache,omitempty"`
	PubSub     string            `json:"pubsub,omitempty"`
	Default    string            `json:"default,omitempty"`
	Groups     map[string]string `json:"groups,omitempty"`
	Extensions map[string]string `json:"extensions,omitempty"`
}

// Clone returns an isolated deep copy of b.
func (b Bindings) Clone() Bindings {
	out := b
	if b.Groups != nil {
		out.Groups = maps.Clone(b.Groups)
	}
	if b.Extensions != nil {
		out.Extensions = maps.Clone(b.Extensions)
	}
	return out
}

// Topology is the validated Tier 0 storage graph shared across engine hosts.
type Topology struct {
	ClusterMode ClusterMode         `json:"clusterMode"`
	Stores      map[string]Endpoint `json:"stores"`
	Bindings    Bindings            `json:"bindings"`
}

// Validate checks internal referential integrity and cluster split-brain invariants.
func (t Topology) Validate() error {
	mode := t.ClusterMode
	if mode == "" {
		mode = ClusterSingleNode
	}
	if mode != ClusterSingleNode && mode != ClusterStatelessHA {
		return fmt.Errorf("%w: unsupported cluster mode %q", ErrInvalidStorageState, mode)
	}
	for id, ep := range t.Stores {
		if strings.TrimSpace(id) == "" || id != ep.ID {
			return fmt.Errorf("%w: store key %q mismatches endpoint ID %q", ErrInvalidStorageState, id, ep.ID)
		}
		if strings.TrimSpace(ep.Driver) == "" || ep.Kind == "" {
			return fmt.Errorf("%w: store %q requires driver and engine kind", ErrInvalidStorageState, id)
		}
		if ep.Locality != LocalityEmbeddedLocal && ep.Locality != LocalityNetworkShared {
			return fmt.Errorf("%w: store %q has invalid locality %q", ErrInvalidStorageState, id, ep.Locality)
		}
	}
	checkRef := func(slot, storeID string) error {
		if storeID == "" {
			return nil
		}
		if _, ok := t.Stores[storeID]; !ok {
			return fmt.Errorf("%w: slot %q references unknown store %q", ErrStoreNotFound, slot, storeID)
		}
		return nil
	}
	for _, pair := range [][2]string{
		{RoleConfig, t.Bindings.Config},
		{RoleAudit, t.Bindings.Audit},
		{RoleJobs, t.Bindings.Jobs},
		{RoleBlob, t.Bindings.Blob},
		{RoleCache, t.Bindings.Cache},
		{RolePubSub, t.Bindings.PubSub},
		{RoleDefault, t.Bindings.Default},
	} {
		if err := checkRef(pair[0], pair[1]); err != nil {
			return err
		}
	}
	for _, group := range slices.Sorted(maps.Keys(t.Bindings.Groups)) {
		if err := checkRef("groups."+group, t.Bindings.Groups[group]); err != nil {
			return err
		}
	}
	for _, ext := range slices.Sorted(maps.Keys(t.Bindings.Extensions)) {
		if err := checkRef("extensions."+ext, t.Bindings.Extensions[ext]); err != nil {
			return err
		}
	}
	if mode == ClusterStatelessHA {
		if ep, ok := t.ResolveRole(RoleConfig); ok && ep.Locality == LocalityEmbeddedLocal {
			return fmt.Errorf("%w: role %q bound to embedded local store %q", ErrClusterLocalStore, RoleConfig, ep.ID)
		}
		if ep, ok := t.ResolveRole(RoleJobs); ok && ep.Locality == LocalityEmbeddedLocal {
			return fmt.Errorf("%w: role %q bound to embedded local store %q", ErrClusterLocalStore, RoleJobs, ep.ID)
		}
	}
	return nil
}

// ResolveRole resolves a logical infrastructure role (config, audit, jobs, blob, cache, pubsub, default).
func (t Topology) ResolveRole(role string) (Endpoint, bool) {
	var id string
	switch role {
	case RoleConfig:
		id = t.Bindings.Config
	case RoleAudit:
		id = t.Bindings.Audit
	case RoleJobs:
		id = t.Bindings.Jobs
		if id == "" {
			id = t.Bindings.Default
		}
	case RoleBlob:
		id = t.Bindings.Blob
	case RoleCache:
		id = t.Bindings.Cache
	case RolePubSub:
		id = t.Bindings.PubSub
	case RoleDefault:
		id = t.Bindings.Default
	default:
		return Endpoint{}, false
	}
	if id == "" {
		return Endpoint{}, false
	}
	ep, ok := t.Stores[id]
	if !ok {
		return Endpoint{}, false
	}
	return ep.Clone(), true
}

// ResolveExtension resolves an extension's bound physical endpoint using hierarchical fallback:
// extensions[manifestID] -> groups[group] -> default.
// When supported is non-empty, the resolved endpoint's EngineKind must match one of the supported kinds.
func (t Topology) ResolveExtension(manifestID, group string, supported ...EngineKind) (Endpoint, error) {
	id := ""
	if manifestID != "" {
		id = t.Bindings.Extensions[manifestID]
	}
	if id == "" && group != "" {
		id = t.Bindings.Groups[group]
	}
	if id == "" {
		id = t.Bindings.Default
	}
	if id == "" {
		return Endpoint{}, fmt.Errorf("%w: extension %q (group %q)", ErrSlotUnbound, manifestID, group)
	}
	ep, ok := t.Stores[id]
	if !ok {
		return Endpoint{}, fmt.Errorf("%w: extension %q references store %q", ErrStoreNotFound, manifestID, id)
	}
	if len(supported) > 0 && !slices.Contains(supported, ep.Kind) {
		return Endpoint{}, fmt.Errorf("%w: extension %q bound to store %q (kind=%s, driver=%s), supported=%v",
			ErrEngineIncompatible, manifestID, ep.ID, ep.Kind, ep.Driver, supported)
	}
	return ep.Clone(), nil
}

// StoresByKind returns all configured endpoints matching kind, sorted deterministically by store ID.
func (t Topology) StoresByKind(kind EngineKind) []Endpoint {
	var out []Endpoint
	for _, id := range slices.Sorted(maps.Keys(t.Stores)) {
		ep := t.Stores[id]
		if ep.Kind == kind {
			out = append(out, ep.Clone())
		}
	}
	return out
}

// StoreSummary is the credential-redacted store entry returned to admin consoles.
type StoreSummary struct {
	ID       string     `json:"id"`
	Driver   string     `json:"driver"`
	Kind     EngineKind `json:"kind"`
	Locality Locality   `json:"locality"`
	Database string     `json:"database,omitempty"`
	Target   string     `json:"target,omitempty"`
}

// TopologyView is the credential-safe snapshot exposed by topology introspection APIs.
type TopologyView struct {
	ClusterMode ClusterMode    `json:"clusterMode"`
	Stores      []StoreSummary `json:"stores"`
	Bindings    Bindings       `json:"bindings"`
}

// RedactedView builds a deterministic, credential-free summary of t.
func (t Topology) RedactedView() TopologyView {
	mode := t.ClusterMode
	if mode == "" {
		mode = ClusterSingleNode
	}
	summaries := make([]StoreSummary, 0, len(t.Stores))
	for _, id := range slices.Sorted(maps.Keys(t.Stores)) {
		ep := t.Stores[id]
		summaries = append(summaries, StoreSummary{
			ID:       ep.ID,
			Driver:   ep.Driver,
			Kind:     ep.Kind,
			Locality: ep.Locality,
			Database: ep.Database,
			Target:   redactTarget(ep),
		})
	}
	return TopologyView{
		ClusterMode: mode,
		Stores:      summaries,
		Bindings:    t.Bindings.Clone(),
	}
}

func redactTarget(ep Endpoint) string {
	if ep.Path != "" {
		return ep.Path
	}
	if ep.URI == "" {
		return ""
	}
	u, err := url.Parse(ep.URI)
	if err != nil {
		return "<redacted>"
	}
	u.User = nil
	u.RawQuery = ""
	return u.String()
}

// Router provides read-only access to the validated storage topology during assembly and runtime.
type Router interface {
	ClusterMode() ClusterMode
	ResolveRole(role string) (Endpoint, bool)
	ResolveExtension(manifestID, group string, supported ...EngineKind) (Endpoint, error)
	StoresByKind(kind EngineKind) []Endpoint
	RedactedView() TopologyView
}

type staticRouter struct{ top Topology }

// NewRouter returns an immutable Router backed by a deep copy of t.
func NewRouter(t Topology) Router {
	cp := Topology{
		ClusterMode: t.ClusterMode,
		Stores:      make(map[string]Endpoint, len(t.Stores)),
		Bindings:    t.Bindings.Clone(),
	}
	for id, ep := range t.Stores {
		cp.Stores[id] = ep.Clone()
	}
	return &staticRouter{top: cp}
}

func (r *staticRouter) ClusterMode() ClusterMode {
	if r.top.ClusterMode == "" {
		return ClusterSingleNode
	}
	return r.top.ClusterMode
}
func (r *staticRouter) ResolveRole(role string) (Endpoint, bool) { return r.top.ResolveRole(role) }
func (r *staticRouter) ResolveExtension(manifestID, group string, supported ...EngineKind) (Endpoint, error) {
	return r.top.ResolveExtension(manifestID, group, supported...)
}
func (r *staticRouter) StoresByKind(kind EngineKind) []Endpoint { return r.top.StoresByKind(kind) }
func (r *staticRouter) RedactedView() TopologyView              { return r.top.RedactedView() }

// ReadinessProbe is contributed by active storage engine hosts to slot "storage.probes@1".
type ReadinessProbe struct {
	ID      string
	StoreID string
	Kind    EngineKind
	Check   func(context.Context) error
}

// ProbeSink receives storage engine readiness probes during assembly.
type ProbeSink interface {
	AddProbe(ReadinessProbe) error
}
