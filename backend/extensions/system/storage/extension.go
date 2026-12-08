// Package storage owns the engine-neutral Tier 0 storage topology router,
// ConfigStore topology synchronizer, dynamic Console storage manager,
// local-key configuration lock policy, and aggregated storage write-readiness probe.
package storage

import (
	"context"
	"errors"
	"log/slog"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/system/storage/internal/readiness"
	"github.com/reina0721/dokidoki/backend/extensions/system/storage/internal/topology"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type Settings = topology.Settings
type RouterMutator = topology.RouterMutator
type Probes = readiness.Collection
type Probers = topology.ProberCollection
type SlotReporters = topology.SlotReporterCollection

func NewProbes() *Probes               { return readiness.NewCollection() }
func NewProbers() *Probers             { return topology.NewProberCollection() }
func NewSlotReporters() *SlotReporters { return topology.NewSlotReporterCollection() }

func LoadTopology(ctx context.Context, section configport.Section) (Settings, error) {
	return topology.Parse(ctx, section)
}

type RouterInputs struct {
	Units    spi.UnitSink
	Settings Settings
}

type RouterOutputs struct {
	Router      storageport.Router
	LocalPolicy configport.LocalKeyPolicy
	Mutator     RouterMutator
}

func RegisterRouter(in RouterInputs) (result RouterOutputs, err error) {
	router := topology.NewDynamicRouter(in.Settings.Topology)
	if in.Units != nil {
		if err := in.Units.Add(host.Unit{
			ID: "system.storage.router",
			Init: func(context.Context, host.ResourceScope, host.TaskScope) error {
				return router.Snapshot().Validate()
			},
		}); err != nil {
			return RouterOutputs{}, err
		}
	}
	return RouterOutputs{
		Router:      router,
		LocalPolicy: in.Settings.LocalPolicy,
		Mutator:     router,
	}, nil
}

type SyncInputs struct {
	Units    spi.UnitSink
	Topology storageport.Router
	Mutator  RouterMutator
	Reader   runtimecfg.Reader
	Admin    runtimecfg.AdminStore
	Logger   *slog.Logger
	Schemas  runtimecfg.SchemaSink
}

func RegisterSync(in SyncInputs) error {
	if in.Topology == nil || in.Mutator == nil || in.Reader == nil {
		return errors.New("system.storage.sync requires storage.topology, storage.router-mutator, and runtimecfg.reader")
	}
	if in.Schemas != nil {
		if err := in.Schemas.AddSchema(topology.SchemaSpec()); err != nil {
			return err
		}
	}
	syncer := topology.NewSyncer(topology.SyncOptions{
		Router:  in.Topology,
		Mutator: in.Mutator,
		Reader:  in.Reader,
		Admin:   in.Admin,
		Logger:  in.Logger,
	})
	if in.Units != nil {
		if err := in.Units.Add(host.Unit{
			ID:      "system.storage.sync",
			Init:    syncer.Init,
			Quiesce: syncer.Quiesce,
		}); err != nil {
			return err
		}
	}
	return nil
}

type ManagerInputs struct {
	Topology      storageport.Router
	Mutator       RouterMutator
	Admin         runtimecfg.AdminStore
	Migrator      storageport.MigrationExecutor
	Clock         clock.Source
	Probers       *Probers
	SlotReporters *SlotReporters
}

func RegisterManager(in ManagerInputs) (manager storageport.Manager, err error) {
	return topology.NewManager(topology.ManagerOptions{
		Router:        in.Topology,
		Mutator:       in.Mutator,
		Admin:         in.Admin,
		Migrator:      in.Migrator,
		Clock:         in.Clock,
		Probers:       in.Probers,
		SlotReporters: in.SlotReporters,
	})
}

type ReadinessInputs struct {
	Probes        *Probes
	Probers       *Probers
	SlotReporters *SlotReporters
}

type ReadinessOutputs struct {
	Check         func(context.Context) error
	Probers       *Probers
	SlotReporters *SlotReporters
}

func RegisterReadiness(in ReadinessInputs) (result ReadinessOutputs, err error) {
	if in.Probes == nil {
		return result, errors.New("missing storage readiness probe collector")
	}
	probers := in.Probers
	if probers == nil {
		probers = NewProbers()
	}
	reporters := in.SlotReporters
	if reporters == nil {
		reporters = NewSlotReporters()
	}
	return ReadinessOutputs{
		Check:         in.Probes.CheckAll,
		Probers:       probers,
		SlotReporters: reporters,
	}, nil
}
