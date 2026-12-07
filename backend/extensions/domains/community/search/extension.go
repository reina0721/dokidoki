// Package search binds the federated cross-genre search, CJK/pinyin/synonym
// autocomplete & spell-check, structured query parser with direct code jump,
// cloud search history sync, anti-spam hot search board, hybrid semantic vector
// search, and perceptual-hash reverse image search domain extension leaf.
package search

import (
	"errors"
	"io"
	"log/slog"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	searchcontract "github.com/reina0721/dokidoki/backend/contracts/infra/search"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/contributions"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/indexing"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/registry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/worker"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type Guard = httpapi.Guard
type VideoResolver = httpapi.VideoResolver
type PreferencesReader = httpapi.PreferencesReader
type Sources = registry.Sources

// NewSources constructs the passive receiver for slot search.sources@1.
func NewSources() *Sources {
	return registry.NewSources()
}

type SetupInputs struct {
	Setups docconn.Preparations
}

func RegisterSetup(in SetupInputs) error {
	return in.Setups.AddSetup(store.Preparation())
}

type SchemaInputs struct {
	Schemas runtimecfg.SchemaSink
}

func RegisterSchema(in SchemaInputs) error {
	return in.Schemas.AddSchema(config.SchemaSpec())
}

type StoreInputs struct {
	Database     docconn.Connection
	Transactions transaction.Transactor
	Clock        clock.Source
	Random       io.Reader
	IndexClient  searchcontract.IndexClient
	Embedder     searchcontract.Embedder
	Jobs         jobs.Enqueuer
	RuntimeCfg   runtimecfg.Reader
}

type StoreOutputs struct {
	Store   api.Store
	Indexer api.Indexer
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	st := &store.SearchStore{
		DB:     in.Database,
		Tx:     in.Transactions,
		Clock:  in.Clock,
		Random: in.Random,
	}
	idx := &indexing.Service{
		Store:       st,
		IndexClient: in.IndexClient,
		Embedder:    in.Embedder,
		Jobs:        in.Jobs,
		RuntimeCfg:  in.RuntimeCfg,
		Clock:       in.Clock,
	}
	return StoreOutputs{
		Store:   st,
		Indexer: idx,
	}, nil
}

type RouteInputs struct {
	Routes      transport.Routes
	Sources     *Sources
	Store       api.Store
	Indexer     api.Indexer
	Guard       Guard
	Responder   transport.Responder
	IndexClient searchcontract.IndexClient
	Embedder    searchcontract.Embedder
	Videos      VideoResolver
	RuntimeCfg  runtimecfg.Reader
	HotCache    hotcache.Factory
	Preferences PreferencesReader
	Jobs        jobs.Enqueuer
	Audit       audit.Recorder
	Admission   admission.Policy
	Clock       clock.Source
}

func RegisterHTTP(in RouteInputs) error {
	sources := in.Sources
	if sources == nil {
		sources = NewSources()
	}
	return httpapi.Handlers{
		Store:       in.Store,
		Indexer:     in.Indexer,
		Sources:     sources.Seal(),
		IndexClient: in.IndexClient,
		Embedder:    in.Embedder,
		Videos:      in.Videos,
		RuntimeCfg:  in.RuntimeCfg,
		HotCache:    in.HotCache,
		Preferences: in.Preferences,
		Jobs:        in.Jobs,
		Guard:       in.Guard,
		Responder:   in.Responder,
		Audit:       in.Audit,
		Admission:   in.Admission,
		Clock:       in.Clock,
	}.Register(in.Routes)
}

type WorkerInputs struct {
	Store       api.Store
	IndexClient searchcontract.IndexClient
	Embedder    searchcontract.Embedder
	Jobs        jobs.Enqueuer
	RuntimeCfg  runtimecfg.Reader
	Clock       clock.Source
	Logger      *slog.Logger
	Handlers    jobs.HandlerSink
}

func RegisterWorker(in WorkerInputs) error {
	if in.Handlers == nil {
		return errors.New("domains.search.worker requires handlers sink")
	}
	svc := &indexing.Service{
		Store:       in.Store,
		IndexClient: in.IndexClient,
		Embedder:    in.Embedder,
		Jobs:        in.Jobs,
		RuntimeCfg:  in.RuntimeCfg,
		Clock:       in.Clock,
	}
	w := worker.IndexWorker{
		Processor: svc,
		Logger:    in.Logger,
	}
	return in.Handlers.AddHandler(w.HandlerSpec())
}

type HotWorkerInputs struct {
	Store      api.Store
	RuntimeCfg runtimecfg.Reader
	Clock      clock.Source
	Logger     *slog.Logger
	Handlers   jobs.HandlerSink
	Schedules  jobs.ScheduleSink
}

func RegisterHotWorker(in HotWorkerInputs) error {
	if in.Handlers == nil || in.Schedules == nil {
		return errors.New("domains.search.hot-worker requires handlers and schedules sinks")
	}
	w := worker.HotBoardWorker{
		Store:      in.Store,
		RuntimeCfg: in.RuntimeCfg,
		Clock:      in.Clock,
		Logger:     in.Logger,
	}
	if err := in.Handlers.AddHandler(w.HandlerSpec()); err != nil {
		return err
	}
	return in.Schedules.AddSchedule(worker.HotBoardScheduleSpec())
}

type ExportInputs struct {
	Store   api.Store
	Sources content.ExportSink
}

func RegisterExport(in ExportInputs) error {
	return in.Sources.AddExportSource(contributions.NewExportSource(in.Store))
}

type CleanupInputs struct {
	Store api.Store
	Hooks content.CleanupSink
}

func RegisterCleanup(in CleanupInputs) error {
	return in.Hooks.AddCleanupHook(contributions.NewCleanupHook(in.Store))
}
