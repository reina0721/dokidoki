// Package datastore provides the engine-agnostic dynamic DataStore coordinator,
// reference-counted EpochPool hot-swap manager, and live cross-engine DataMigrator.
package datastore

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	datastoreport "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/system/datastore/internal/coord"
	"github.com/reina0721/dokidoki/backend/extensions/system/datastore/internal/repair"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

// StoreRegistry exposes active scoped DataStore handles for cross-store relays.
type StoreRegistry interface {
	ActiveStores() []datastoreport.Store
	StoreForScope(scope spi.ConsumerScope) (datastoreport.Store, error)
}

// Drivers collects pluggable DataStore driver plugins during assembly.
type Drivers struct {
	collection *coord.DriverCollection
}

// NewDrivers constructs a passive receiver for slot "datastore.drivers@1".
func NewDrivers() *Drivers {
	return &Drivers{collection: coord.NewDriverCollection()}
}

// AddDriver registers one engine driver plugin.
func (d *Drivers) AddDriver(plugin datastoreport.DriverPlugin) error {
	return d.collection.AddDriver(plugin)
}

// DriverID returns the stable submission identity of plugin.
func (d *Drivers) DriverID(plugin datastoreport.DriverPlugin) string {
	return d.collection.DriverID(plugin)
}

// Schemas collects extension DataStore schema specifications during assembly.
type Schemas struct {
	collection *coord.SchemaCollection
}

// NewSchemas constructs a passive receiver for slot "datastore.schemas@1".
func NewSchemas() *Schemas {
	return &Schemas{collection: coord.NewSchemaCollection()}
}

// AddSchema registers an unscoped schema specification.
func (s *Schemas) AddSchema(spec datastoreport.SchemaSpec) error {
	return s.collection.AddSchema(spec)
}

// AddScopedSchema registers a schema specification tagged with its submitting scope.
func (s *Schemas) AddScopedSchema(scope spi.ConsumerScope, spec datastoreport.SchemaSpec) error {
	return s.collection.AddScopedSchema(scope, spec)
}

// SchemaID returns the stable submission identity of spec.
func (s *Schemas) SchemaID(spec datastoreport.SchemaSpec) string {
	return s.collection.SchemaID(spec)
}

// Inputs defines the named assembly dependencies for system.datastore.coordinator.
type Inputs struct {
	Units         spi.UnitSink
	Topology      storageport.Router
	Clock         clock.Source
	Logger        *slog.Logger
	Drivers       *Drivers
	Schemas       *Schemas
	Probes        storageport.ProbeSink
	SlotReporters storageport.SlotReporterSink
}

// Outputs defines the capabilities provided by system.datastore.coordinator.
type Outputs struct {
	BindStore  func(spi.ConsumerScope) (datastoreport.Store, error)
	Migrator   storageport.MigrationExecutor
	Registry   StoreRegistry
	Governance storageport.DataStoreGovernance
}

// Register binds the dynamic DataStore coordinator without executing I/O.
func Register(in Inputs) (result Outputs, err error) {
	if in.Topology == nil || in.Units == nil {
		return result, errors.New("system.datastore.coordinator requires storage.topology and unit sink")
	}
	var drivers *coord.DriverCollection
	if in.Drivers != nil {
		drivers = in.Drivers.collection
	} else {
		drivers = coord.NewDriverCollection()
	}
	var schemas *coord.SchemaCollection
	if in.Schemas != nil {
		schemas = in.Schemas.collection
	} else {
		schemas = coord.NewSchemaCollection()
	}

	c := coord.New(coord.Options{
		Topology: in.Topology,
		Clock:    in.Clock,
		Logger:   in.Logger,
		Drivers:  drivers,
		Schemas:  schemas,
	})

	if in.Probes != nil {
		if err := in.Probes.AddProbe(storageport.ReadinessProbe{
			ID:      "datastore",
			StoreID: "datastore-coordinator",
			Check:   c.Probe,
		}); err != nil {
			return result, err
		}
	}
	if in.SlotReporters != nil {
		if err := in.SlotReporters.AddSlotReporter(storageport.SlotStatusReporter{
			ID:     "datastore",
			Report: c.SlotStatuses,
		}); err != nil {
			return result, err
		}
	}
	initBudget := computeInitBudget(in.Topology)
	if err := in.Units.Add(host.Unit{
		ID:         "system.datastore.coordinator",
		InitBudget: initBudget,
		Init:       c.Init,
		Quiesce:    c.Quiesce,
	}); err != nil {
		return result, err
	}

	return Outputs{
		BindStore:  c.BindStore,
		Migrator:   c.Migrator(),
		Registry:   c,
		Governance: c,
	}, nil
}

// RepairRunner executes checkpointed domain maintenance repairs over datastore.
type RepairRunner interface {
	RunRepairs(ctx context.Context, mode string, actions []maintenance.Repair) ([]maintenance.RepairResult, error)
}

// RepairRunnerInputs defines dependencies for system.datastore.repair-runner.
type RepairRunnerInputs struct {
	Store datastoreport.Store
}

// BindRepairRunner registers the engine-agnostic maintenance repair runner without I/O.
func BindRepairRunner(in RepairRunnerInputs) (runner RepairRunner, err error) {
	if in.Store == nil {
		return nil, errors.New("system.datastore.repair-runner requires datastore.store")
	}
	return repair.Runner{Store: in.Store}, nil
}

func computeInitBudget(router storageport.Router) time.Duration {
	const multiplier = 3
	base := 8 * time.Second
	if router != nil {
		if ep, ok := router.ResolveRole(storageport.RoleDefault); ok && ep.Timeout != "" {
			if d, err := time.ParseDuration(ep.Timeout); err == nil && d > 0 {
				base = d
			}
		}
	}
	if base > time.Duration(math.MaxInt64/multiplier) {
		return time.Duration(math.MaxInt64)
	}
	return base * multiplier
}
