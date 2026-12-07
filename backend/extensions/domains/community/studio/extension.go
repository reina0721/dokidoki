// Package studio binds the creator studio domain extension leaf covering
// cross-genre cloud drafts, minute-precision scheduled publishing, lossless
// video source replacement, A/B cover experiments, watermarks, batch manuscript
// operations, interaction inbox & blocked words, creator KPI/funnel/audience
// analytics, async CSV/PDF exports, and copyright/fingerprint/DMCA protection.
package studio

import (
	"io"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/internal/contributions"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/internal/registry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/internal/worker"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type Guard = httpapi.Guard
type VideoResolver = httpapi.VideoResolver
type VideoStudioPort = httpapi.VideoStudioPort
type PurposeUpload = httpapi.PurposeUploadSigner
type PublishHooks = registry.PublishHooks
type SearchIndexer = worker.SearchIndexer

// NewPublishHooks constructs the passive contribution receiver for studio.publish-hooks@1.
func NewPublishHooks() *PublishHooks {
	return registry.NewPublishHooks()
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
	HotCache     hotcache.Factory
}

type StoreOutputs struct {
	Store         api.Store
	CreatorFilter api.CreatorFilter
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	st := &store.StudioStore{
		DB:     in.Database,
		Tx:     in.Transactions,
		Clock:  in.Clock,
		Random: in.Random,
	}
	if err := st.InitCache(in.HotCache); err != nil {
		return StoreOutputs{}, err
	}
	return StoreOutputs{
		Store:         st,
		CreatorFilter: st,
	}, nil
}

type RouteInputs struct {
	Routes        transport.Routes
	Store         api.Store
	VideoResolver VideoResolver
	VideoStudio   VideoStudioPort
	PurposeUpload PurposeUpload
	Objects       objectstore.Store
	Jobs          jobs.Enqueuer
	RuntimeCfg    runtimecfg.Reader
	Guard         Guard
	Responder     transport.Responder
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:         in.Store,
		VideoResolver: in.VideoResolver,
		VideoStudio:   in.VideoStudio,
		PurposeUpload: in.PurposeUpload,
		Objects:       in.Objects,
		Jobs:          in.Jobs,
		RuntimeCfg:    in.RuntimeCfg,
		Guard:         in.Guard,
		Responder:     in.Responder,
		Audit:         in.Audit,
		Admission:     in.Admission,
		Clock:         in.Clock,
	}.Register(in.Routes)
}

type WorkerInputs struct {
	Store         api.Store
	PublishHooks  *PublishHooks
	SearchIndex   search.IndexClient
	SearchIndexer SearchIndexer
	FeedFanout    any
	Clock         clock.Source
	Handlers      jobs.HandlerSink
	Schedules     jobs.ScheduleSink
}

func RegisterWorker(in WorkerInputs) error {
	hooks := in.PublishHooks
	if hooks == nil {
		hooks = NewPublishHooks()
	}
	runner := &worker.PublishRunner{
		Store:         in.Store,
		Hooks:         hooks.Seal(),
		SearchIndex:   in.SearchIndex,
		SearchIndexer: in.SearchIndexer,
		FeedFanout:    in.FeedFanout,
		Clock:         in.Clock,
	}
	if err := in.Handlers.AddHandler(runner.HandlerSpec()); err != nil {
		return err
	}
	return in.Schedules.AddSchedule(runner.ScheduleSpec())
}

type ExportWorkerInputs struct {
	Store    api.Store
	Objects  objectstore.Store
	Clock    clock.Source
	Handlers jobs.HandlerSink
}

func RegisterExportWorker(in ExportWorkerInputs) error {
	runner := &worker.ExportRunner{
		Store:   in.Store,
		Objects: in.Objects,
		Clock:   in.Clock,
	}
	return in.Handlers.AddHandler(runner.HandlerSpec())
}

type AssetInputs struct {
	Database docconn.Connection
	Out      media.SourceSink
}

func RegisterAssets(in AssetInputs) error {
	return in.Out.AddSource(media.Source{
		ID:     "studio",
		Reader: store.AssetReader{Database: in.Database},
	})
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
