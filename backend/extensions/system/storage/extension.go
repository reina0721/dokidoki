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
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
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
type ObjectStores = topology.ObjectStoreCollection
type BlobMigrators = topology.BlobMigratorCollection

func NewProbes() *Probes               { return readiness.NewCollection() }
func NewProbers() *Probers             { return topology.NewProberCollection() }
func NewSlotReporters() *SlotReporters { return topology.NewSlotReporterCollection() }
func NewObjectStores() *ObjectStores   { return topology.NewObjectStoreCollection() }
func NewBlobMigrators() *BlobMigrators { return topology.NewBlobMigratorCollection() }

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
	router := topology.NewDynamicRouterWithDataDir(in.Settings.Topology, in.Settings.DataDir)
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
		for _, spec := range []runtimecfg.SchemaSpec{
			topology.SchemaSpec(),
			topology.BackupPolicySchemaSpec(),
			topology.MigrationsSchemaSpec(),
		} {
			if err := in.Schemas.AddSchema(spec); err != nil {
				return err
			}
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

type HydrateSettings struct {
	SeedIfMissing bool
}

func LoadHydrateSettings(ctx context.Context, section configport.Section) (HydrateSettings, error) {
	if err := ctx.Err(); err != nil {
		return HydrateSettings{}, err
	}
	target := ""
	if section != nil {
		v, _ := section.Lookup("OPS_TARGET")
		target = v
	}
	switch target {
	case "search-index", "mail-delivery":
		return HydrateSettings{SeedIfMissing: false}, nil
	default:
		return HydrateSettings{SeedIfMissing: true}, nil
	}
}

type HydrateInputs struct {
	Units    spi.UnitSink
	Settings HydrateSettings
	Topology storageport.Router
	Mutator  RouterMutator
	Reader   runtimecfg.Reader
	Admin    runtimecfg.AdminStore
	Logger   *slog.Logger
	Schemas  runtimecfg.SchemaSink
}

func RegisterHydrate(in HydrateInputs) error {
	if in.Topology == nil || in.Mutator == nil || in.Reader == nil {
		return errors.New("system.storage.hydrate requires storage.topology, storage.router-mutator, and runtimecfg.reader")
	}
	if in.Schemas != nil {
		for _, spec := range []runtimecfg.SchemaSpec{
			topology.SchemaSpec(),
			topology.BackupPolicySchemaSpec(),
			topology.MigrationsSchemaSpec(),
		} {
			if err := in.Schemas.AddSchema(spec); err != nil {
				return err
			}
		}
	}
	var admin runtimecfg.AdminStore
	if in.Settings.SeedIfMissing {
		admin = in.Admin
	}
	syncer := topology.NewSyncer(topology.SyncOptions{
		Router:  in.Topology,
		Mutator: in.Mutator,
		Reader:  in.Reader,
		Admin:   admin,
		Logger:  in.Logger,
	})
	if in.Units != nil {
		if err := in.Units.Add(host.Unit{
			ID:      "system.storage.hydrate",
			Init:    syncer.Init,
			Quiesce: syncer.Quiesce,
		}); err != nil {
			return err
		}
	}
	return nil
}

type ManagerInputs struct {
	Units          spi.UnitSink
	Topology       storageport.Router
	Mutator        RouterMutator
	Admin          runtimecfg.AdminStore
	Migrator       storageport.MigrationExecutor
	DataGovernance storageport.DataStoreGovernance
	Objects        objectstore.Store
	BlobMigrators  *BlobMigrators
	Clock          clock.Source
	Logger         *slog.Logger
	Probers        *Probers
	SlotReporters  *SlotReporters
}

type ManagerOutputs struct {
	Manager    storageport.Manager
	Governance storageport.GovernanceManager
}

func RegisterManager(in ManagerInputs) (result ManagerOutputs, err error) {
	mgr, err := topology.NewManager(topology.ManagerOptions{
		Router:         in.Topology,
		Mutator:        in.Mutator,
		Admin:          in.Admin,
		Migrator:       in.Migrator,
		DataGovernance: in.DataGovernance,
		Objects:        in.Objects,
		BlobMigrators:  in.BlobMigrators,
		Clock:          in.Clock,
		Logger:         in.Logger,
		Probers:        in.Probers,
		SlotReporters:  in.SlotReporters,
	})
	if err != nil {
		return ManagerOutputs{}, err
	}
	if in.Units != nil {
		if err := in.Units.Add(host.Unit{
			ID: "system.storage.manager",
			Background: func(_ context.Context, _ host.ResourceScope, tasks host.TaskScope) error {
				return tasks.Go("storage-backup-scheduler", false, mgr.RunBackupScheduler)
			},
		}); err != nil {
			return ManagerOutputs{}, err
		}
	}
	return ManagerOutputs{
		Manager:    mgr,
		Governance: mgr,
	}, nil
}

type ReadinessInputs struct {
	Probes        *Probes
	Probers       *Probers
	SlotReporters *SlotReporters
	ObjectStores  *ObjectStores
	BlobMigrators *BlobMigrators
}

type ReadinessOutputs struct {
	Check         func(context.Context) error
	Probers       *Probers
	SlotReporters *SlotReporters
	ObjectStores  objectstore.Store
	BlobMigrators *BlobMigrators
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
	objStores := in.ObjectStores
	if objStores == nil {
		objStores = NewObjectStores()
	}
	blobMigs := in.BlobMigrators
	if blobMigs == nil {
		blobMigs = NewBlobMigrators()
	}
	return ReadinessOutputs{
		Check:         in.Probes.CheckAll,
		Probers:       probers,
		SlotReporters: reporters,
		ObjectStores:  objStores,
		BlobMigrators: blobMigs,
	}, nil
}
