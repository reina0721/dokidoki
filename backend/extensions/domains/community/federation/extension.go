// Package federation binds the optional ActivityPub and AT Protocol Fediverse bridge
// domain extension leaf (disabled by default via runtimecfg namespace "federation").
package federation

import (
	"errors"
	"io"
	"log/slog"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/internal/contributions"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/internal/engine"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/internal/worker"
)

type Guard = httpapi.Guard

type SetupInputs struct {
	Schemas datastore.SchemaSink
}

func RegisterSetup(in SetupInputs) error {
	if in.Schemas == nil {
		return errors.New("domains.federation.setup requires datastore schema sink")
	}
	return in.Schemas.AddSchema(store.Schema())
}

type SchemaInputs struct {
	Schemas runtimecfg.SchemaSink
}

func RegisterSchema(in SchemaInputs) error {
	if in.Schemas == nil {
		return errors.New("domains.federation.schema requires runtimecfg schema sink")
	}
	return in.Schemas.AddSchema(config.SchemaSpec())
}

type StoreInputs struct {
	Store  datastore.Store
	Clock  clock.Source
	Random io.Reader
}

type StoreOutputs struct {
	Store api.Store
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	return StoreOutputs{
		Store: &store.FederationStore{
			Store:  in.Store,
			Clock:  in.Clock,
			Random: in.Random,
		},
	}, nil
}

type EngineInputs struct {
	HotCache   hotcache.Factory
	Store      api.Store
	SafeHTTP   SafeHTTPClient
	Jobs       jobs.Enqueuer
	RuntimeCfg runtimecfg.Reader
	Clock      clock.Source
	Random     io.Reader
	Logger     *slog.Logger
}

type EngineOutputs struct {
	Engine api.Engine
}

func BindEngine(in EngineInputs) (out EngineOutputs, err error) {
	keys, err := engine.RemoteKeys(in.HotCache)
	if err != nil {
		return EngineOutputs{}, err
	}
	return EngineOutputs{
		Engine: engine.New(engine.Options{
			Store:         in.Store,
			RemoteKeys:    keys,
			SignedDeliver: adaptSignedDeliver(in.SafeHTTP, in.Store, in.RuntimeCfg),
			KeyFetcher:    adaptRemoteKeyFetcher(in.SafeHTTP, in.Store, in.RuntimeCfg),
			Jobs:          in.Jobs,
			RuntimeCfg:    in.RuntimeCfg,
			Clock:         in.Clock,
			Random:        in.Random,
			Logger:        in.Logger,
		}),
	}, nil
}

type WorkerInputs struct {
	Engine   api.Engine
	Logger   *slog.Logger
	Handlers jobs.HandlerSink
}

func RegisterWorker(in WorkerInputs) error {
	if in.Handlers == nil {
		return errors.New("domains.federation.worker requires job handler sink")
	}
	return in.Handlers.AddHandler(worker.DeliverActivityHandler(in.Engine, in.Logger))
}

type RouteInputs struct {
	Routes     transport.Routes
	Store      api.Store
	Engine     api.Engine
	RuntimeCfg runtimecfg.Reader
	Guard      Guard
	Responder  transport.Responder
	Audit      audit.Recorder
	Admission  admission.Policy
	Clock      clock.Source
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:      in.Store,
		Engine:     in.Engine,
		RuntimeCfg: in.RuntimeCfg,
		Guard:      in.Guard,
		Responder:  in.Responder,
		Audit:      in.Audit,
		Admission:  in.Admission,
		Clock:      in.Clock,
	}.Register(in.Routes)
}

type ExportInputs struct {
	Store   api.Store
	Sources content.ExportSink
}

func RegisterExport(in ExportInputs) error {
	if in.Sources == nil {
		return errors.New("domains.federation.export requires export source sink")
	}
	return in.Sources.AddExportSource(contributions.NewExportSource(in.Store))
}

type CleanupInputs struct {
	Store api.Store
	Hooks content.CleanupSink
}

func RegisterCleanup(in CleanupInputs) error {
	if in.Hooks == nil {
		return errors.New("domains.federation.cleanup requires account cleanup sink")
	}
	return in.Hooks.AddCleanupHook(contributions.NewCleanupHook(in.Store))
}
