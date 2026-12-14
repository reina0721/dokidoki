// Package coord implements the engine-agnostic dynamic DataStore coordinator,
// reference-counted EpochPool hot-swap manager, scoped proxy store, and live
// cross-engine DataMigrator.
package coord

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	datastoreport "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
)

// DriverCollection collects pluggable datastore.DriverPlugin implementations during assembly.
type DriverCollection struct {
	mu       sync.RWMutex
	byID     map[string]datastoreport.DriverPlugin
	byDriver map[string]datastoreport.DriverPlugin
	sealed   bool
}

// NewDriverCollection constructs an empty DriverCollection.
func NewDriverCollection() *DriverCollection {
	return &DriverCollection{
		byID:     map[string]datastoreport.DriverPlugin{},
		byDriver: map[string]datastoreport.DriverPlugin{},
	}
}

// DriverID returns the submission identity of plugin.
func (c *DriverCollection) DriverID(plugin datastoreport.DriverPlugin) string {
	return strings.TrimSpace(plugin.ID)
}

// AddDriver validates and registers plugin by ID and canonical driver aliases.
func (c *DriverCollection) AddDriver(plugin datastoreport.DriverPlugin) error {
	id := strings.TrimSpace(plugin.ID)
	if id == "" || plugin.Open == nil {
		return fmt.Errorf("datastore driver %q requires ID and Open function", plugin.ID)
	}
	if len(plugin.Drivers) == 0 {
		return fmt.Errorf("datastore driver %q must declare at least one canonical driver name", id)
	}
	normalized := make([]string, 0, len(plugin.Drivers))
	seenLocal := map[string]bool{}
	for _, raw := range plugin.Drivers {
		name := normalizeDriverName(raw)
		if name == "" {
			return fmt.Errorf("datastore driver %q contains empty driver name", id)
		}
		if seenLocal[name] {
			continue
		}
		seenLocal[name] = true
		normalized = append(normalized, name)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sealed {
		return errors.New("datastore driver collection is sealed")
	}
	if _, exists := c.byID[id]; exists {
		return fmt.Errorf("duplicate datastore driver ID %q", id)
	}
	for _, name := range normalized {
		if existing, exists := c.byDriver[name]; exists {
			return fmt.Errorf("datastore driver %q already registered by plugin %q", name, existing.ID)
		}
	}
	cp := plugin
	cp.ID = id

	cp.Drivers = normalized
	c.byID[id] = cp
	for _, name := range normalized {
		c.byDriver[name] = cp
	}
	return nil
}

func (c *DriverCollection) freeze() {
	c.mu.Lock()
	c.sealed = true
	c.mu.Unlock()
}

// Lookup finds the registered DriverPlugin handling driverName.
func (c *DriverCollection) Lookup(driverName string) (datastoreport.DriverPlugin, bool) {
	if c == nil {
		return datastoreport.DriverPlugin{}, false
	}
	key := normalizeDriverName(driverName)
	c.mu.RLock()
	plugin, ok := c.byDriver[key]
	c.mu.RUnlock()
	return plugin, ok
}

func normalizeDriverName(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "sqlite", "sqlite3":
		return "sqlite"
	case "postgres", "postgresql", "pg":
		return "postgresql"
	case "mongo", "mongodb":
		return "mongodb"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

// ScopedSchema pairs a SchemaSpec with the submitting ConsumerScope.
type ScopedSchema struct {
	Scope spi.ConsumerScope
	Spec  datastoreport.SchemaSpec
}

// SchemaCollection collects extension persistence SchemaSpecs during assembly.
type SchemaCollection struct {
	mu      sync.RWMutex
	entries []ScopedSchema
	byID    map[string]bool
	sealed  bool
}

// NewSchemaCollection constructs an empty SchemaCollection.
func NewSchemaCollection() *SchemaCollection {
	return &SchemaCollection{
		byID: map[string]bool{},
	}
}

// SchemaID returns the submission identity of spec.
func (c *SchemaCollection) SchemaID(spec datastoreport.SchemaSpec) string {
	return strings.TrimSpace(spec.ID)
}

// AddSchema registers an unscoped schema specification.
func (c *SchemaCollection) AddSchema(spec datastoreport.SchemaSpec) error {
	return c.AddScopedSchema(spi.ConsumerScope{}, spec)
}

// AddScopedSchema validates and registers spec tagged with scope.
func (c *SchemaCollection) AddScopedSchema(scope spi.ConsumerScope, spec datastoreport.SchemaSpec) error {
	id := strings.TrimSpace(spec.ID)
	if id == "" {
		return errors.New("datastore schema spec requires non-empty ID")
	}
	for _, col := range spec.Collections {
		if strings.TrimSpace(col.Name) == "" {
			return fmt.Errorf("datastore schema %q contains collection with empty name", id)
		}
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sealed {
		return errors.New("datastore schema collection is sealed")
	}
	if c.byID[id] {
		return fmt.Errorf("duplicate datastore schema ID %q", id)
	}
	cp := spec
	cp.ID = id
	cp.SequencePrefixes = slices.Clone(spec.SequencePrefixes)
	if len(spec.Collections) > 0 {
		cp.Collections = make([]datastoreport.CollectionSpec, len(spec.Collections))
		for i, col := range spec.Collections {
			colCopy := col
			colCopy.Name = strings.TrimSpace(col.Name)
			if colCopy.PrimaryKey == "" {
				colCopy.PrimaryKey = "_id"
			}
			if len(col.Indexes) > 0 {
				colCopy.Indexes = slices.Clone(col.Indexes)
			}
			cp.Collections[i] = colCopy
		}
	}
	c.byID[id] = true
	c.entries = append(c.entries, ScopedSchema{
		Scope: scope,
		Spec:  cp,
	})
	return nil
}

// Freeze seals the collection and returns all schemas sorted deterministically by (Order, Suborder, ID).
func (c *SchemaCollection) Freeze() []ScopedSchema {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sealed = true
	return c.sortedLocked()
}

// Snapshot returns a deterministic sorted copy of all registered schemas.
func (c *SchemaCollection) Snapshot() []ScopedSchema {
	if c == nil {
		return nil
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.sortedLocked()
}

func (c *SchemaCollection) sortedLocked() []ScopedSchema {
	ordered := slices.Clone(c.entries)
	slices.SortFunc(ordered, func(a, b ScopedSchema) int {
		return cmp.Or(
			cmp.Compare(a.Spec.Order, b.Spec.Order),
			cmp.Compare(a.Spec.Suborder, b.Spec.Suborder),
			strings.Compare(a.Spec.ID, b.Spec.ID),
		)
	})
	return ordered
}

// scopeOwner returns the canonical owner identifier for isolation and slot keying.
func scopeOwner(scope spi.ConsumerScope) string {
	if id := strings.TrimSpace(scope.ManifestID); id != "" {
		return id
	}
	if id := strings.TrimSpace(scope.UnitID); id != "" {
		return id
	}
	return "system.datastore"
}

// resolveScope resolves a ConsumerScope to its physical storage.Endpoint and logical slot name.
func resolveScope(top storageport.Topology, scope spi.ConsumerScope) (storageport.Endpoint, string, error) {
	manifestID := strings.TrimSpace(scope.ManifestID)
	group := strings.TrimSpace(scope.Group)

	switch manifestID {
	case "system.jobs":
		ep, ok := top.ResolveRole(storageport.RoleJobs)
		if !ok {
			return storageport.Endpoint{}, storageport.RoleJobs, fmt.Errorf("%w: role %q", storageport.ErrSlotUnbound, storageport.RoleJobs)
		}
		if !storageport.IsDataStoreKind(ep.Kind) {
			return storageport.Endpoint{}, storageport.RoleJobs, fmt.Errorf("%w: system.jobs bound to store %q (kind=%s)", storageport.ErrEngineIncompatible, ep.ID, ep.Kind)
		}
		return ep, storageport.RoleJobs, nil
	case "system.auditstore":
		ep, ok := top.ResolveRole(storageport.RoleAudit)
		if !ok {
			return storageport.Endpoint{}, storageport.RoleAudit, fmt.Errorf("%w: role %q", storageport.ErrSlotUnbound, storageport.RoleAudit)
		}
		if !storageport.IsDataStoreKind(ep.Kind) {
			return storageport.Endpoint{}, storageport.RoleAudit, fmt.Errorf("%w: system.auditstore bound to store %q (kind=%s)", storageport.ErrEngineIncompatible, ep.ID, ep.Kind)
		}
		return ep, storageport.RoleAudit, nil
	case "system.eventbus":
		ep, ok := top.ResolveRole(storageport.RoleJobs)
		slot := storageport.RoleJobs
		if !ok {
			ep, ok = top.ResolveRole(storageport.RoleDefault)
			slot = storageport.RoleDefault
		}
		if !ok {
			return storageport.Endpoint{}, slot, fmt.Errorf("%w: system.eventbus role %q", storageport.ErrSlotUnbound, slot)
		}
		if !storageport.IsDataStoreKind(ep.Kind) {
			return storageport.Endpoint{}, slot, fmt.Errorf("%w: system.eventbus bound to store %q (kind=%s)", storageport.ErrEngineIncompatible, ep.ID, ep.Kind)
		}
		return ep, slot, nil
	case "", "system.datastore":
		if group == "" {
			ep, ok := top.ResolveRole(storageport.RoleDefault)
			if !ok {
				return storageport.Endpoint{}, storageport.RoleDefault, fmt.Errorf("%w: role %q", storageport.ErrSlotUnbound, storageport.RoleDefault)
			}
			if !storageport.IsDataStoreKind(ep.Kind) {
				return storageport.Endpoint{}, storageport.RoleDefault, fmt.Errorf("%w: default role bound to store %q (kind=%s)", storageport.ErrEngineIncompatible, ep.ID, ep.Kind)
			}
			return ep, storageport.RoleDefault, nil
		}
	}

	ep, err := top.ResolveExtension(manifestID, group, storageport.KindRelational, storageport.KindDocument)
	if err != nil {
		return storageport.Endpoint{}, "datastore", err
	}
	return ep, "datastore", nil
}

// resolveScopePool resolves a ConsumerScope to its full ResolvedPool (primary + read replicas)
// when bound to a StoragePool, or a single-primary ResolvedPool otherwise.
func resolveScopePool(top storageport.Topology, scope spi.ConsumerScope) (storageport.ResolvedPool, string, error) {
	ep, slotName, err := resolveScope(top, scope)
	if err != nil {
		return storageport.ResolvedPool{}, slotName, err
	}
	manifestID := strings.TrimSpace(scope.ManifestID)
	group := strings.TrimSpace(scope.Group)
	var targetID string
	switch manifestID {
	case "system.jobs":
		targetID = top.Bindings.Jobs
		if targetID == "" {
			targetID = top.Bindings.Default
		}
	case "system.auditstore":
		targetID = top.Bindings.Audit
		if targetID == "" {
			targetID = top.Bindings.Default
		}
	case "system.eventbus":
		targetID = top.Bindings.Jobs
		if targetID == "" {
			targetID = top.Bindings.Default
		}
	default:
		if manifestID != "" && top.Bindings.Extensions != nil && top.Bindings.Extensions[manifestID] != "" {
			targetID = top.Bindings.Extensions[manifestID]
		} else if group != "" && top.Bindings.Groups != nil && top.Bindings.Groups[group] != "" {
			targetID = top.Bindings.Groups[group]
		} else {
			targetID = top.Bindings.Default
		}
	}
	if rp, ok := top.ResolvePool(targetID); ok && rp.Primary.ID == ep.ID {
		return rp, slotName, nil
	}
	return storageport.ResolvedPool{
		PoolID:  ep.ID,
		Primary: ep,
	}, slotName, nil
}

func resolvedPoolEqual(a, b storageport.ResolvedPool) bool {
	if a.PoolID != b.PoolID || !endpointEqual(a.Primary, b.Primary) || len(a.ReadReplicas) != len(b.ReadReplicas) {
		return false
	}
	for i := range a.ReadReplicas {
		if !endpointEqual(a.ReadReplicas[i], b.ReadReplicas[i]) {
			return false
		}
	}
	return true
}

// endpointEqual reports whether two Endpoints have identical connection and pool parameters.
func endpointEqual(a, b storageport.Endpoint) bool {
	return a.ID == b.ID &&
		normalizeDriverName(a.Driver) == normalizeDriverName(b.Driver) &&
		a.Kind == b.Kind &&
		a.Locality == b.Locality &&
		a.URI == b.URI &&
		a.Path == b.Path &&
		a.Database == b.Database &&
		a.Username == b.Username &&
		a.Password == b.Password &&
		a.TLSCA == b.TLSCA &&
		a.TLSCert == b.TLSCert &&
		a.TLSKey == b.TLSKey &&
		a.MaxPoolSize == b.MaxPoolSize &&
		a.Timeout == b.Timeout &&
		maps.Equal(a.Options, b.Options)
}
