// Package openplatform binds the creator/circle webhooks, official bots slash-command gateway,
// and standard RSS/Atom/JSON Feed syndication domain extension leaf.
package openplatform

import (
	"errors"
	"io"
	"log/slog"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/openplatform/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/openplatform/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/openplatform/internal/contributions"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/openplatform/internal/dispatcher"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/openplatform/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/openplatform/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/openplatform/internal/worker"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type Guard = httpapi.Guard
type SyndicationSources = dispatcher.SyndicationSources
type VideoCards = api.VideoCards
type ProfileCards = api.ProfileCards

// NewSyndicationSources constructs the passive contribution receiver for syndication.sources@1.
func NewSyndicationSources() *SyndicationSources {
	return dispatcher.NewSyndicationSources()
}

type SetupInputs struct {
	Setups docconn.Preparations
}

func RegisterSetup(in SetupInputs) error {
	if in.Setups == nil {
		return errors.New("domains.openplatform.setup requires database setup receiver")
	}
	return in.Setups.AddSetup(store.Preparation())
}

type SchemaInputs struct {
	Schemas runtimecfg.SchemaSink
}

func RegisterSchema(in SchemaInputs) error {
	if in.Schemas == nil {
		return errors.New("domains.openplatform.schema requires runtimecfg schema sink")
	}
	return in.Schemas.AddSchema(config.SchemaSpec())
}

type StoreInputs struct {
	Database     docconn.Connection
	Transactions transaction.Transactor
	Clock        clock.Source
	Random       io.Reader
}

type StoreOutputs struct {
	Store api.Store
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	return StoreOutputs{
		Store: &store.OpenPlatformStore{
			DB:     in.Database,
			Tx:     in.Transactions,
			Clock:  in.Clock,
			Random: in.Random,
		},
	}, nil
}

type DispatcherInputs struct {
	Store              api.Store
	SyndicationSources *SyndicationSources
	SafeHTTP           SafeHTTPClient
	Jobs               jobs.Enqueuer
	RuntimeCfg         runtimecfg.Reader
	Clock              clock.Source
	Random             io.Reader
	Logger             *slog.Logger
	VideoCards         VideoCards
	ProfileCards       ProfileCards
}

type DispatcherOutputs struct {
	Dispatcher api.Dispatcher
}

func BindDispatcher(in DispatcherInputs) (out DispatcherOutputs, err error) {
	sources := in.SyndicationSources
	if sources == nil {
		sources = NewSyndicationSources()
	}
	return DispatcherOutputs{
		Dispatcher: dispatcher.New(dispatcher.Options{
			Store:              in.Store,
			SyndicationSources: sources.Seal(),
			Poster:             adaptSafeHTTPPoster(in.SafeHTTP),
			Jobs:               in.Jobs,
			RuntimeCfg:         in.RuntimeCfg,
			Clock:              in.Clock,
			Random:             in.Random,
			Logger:             in.Logger,
			VideoCards:         in.VideoCards,
			ProfileCards:       in.ProfileCards,
		}),
	}, nil
}

type WorkerInputs struct {
	Dispatcher api.Dispatcher
	Logger     *slog.Logger
	Handlers   jobs.HandlerSink
}

func RegisterWorker(in WorkerInputs) error {
	if in.Handlers == nil {
		return errors.New("domains.openplatform.worker requires job handler sink")
	}
	return in.Handlers.AddHandler(worker.WebhookDeliverHandler(in.Dispatcher, in.Logger))
}

type RouteInputs struct {
	Routes     transport.Routes
	Store      api.Store
	Dispatcher api.Dispatcher
	RuntimeCfg runtimecfg.Reader
	Guard      Guard
	Responder  transport.Responder
	Audit      audit.Recorder
	Admission  admission.Policy
	Clock      clock.Source
	Random     io.Reader
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:      in.Store,
		Dispatcher: in.Dispatcher,
		RuntimeCfg: in.RuntimeCfg,
		Guard:      in.Guard,
		Responder:  in.Responder,
		Audit:      in.Audit,
		Admission:  in.Admission,
		Clock:      in.Clock,
		Random:     in.Random,
	}.Register(in.Routes)
}

type ExportInputs struct {
	Store   api.Store
	Sources content.ExportSink
}

func RegisterExport(in ExportInputs) error {
	if in.Sources == nil {
		return errors.New("domains.openplatform.export requires export source sink")
	}
	return in.Sources.AddExportSource(contributions.NewExportSource(in.Store))
}

type CleanupInputs struct {
	Store api.Store
	Hooks content.CleanupSink
}

func RegisterCleanup(in CleanupInputs) error {
	if in.Hooks == nil {
		return errors.New("domains.openplatform.cleanup requires account cleanup sink")
	}
	return in.Hooks.AddCleanupHook(contributions.NewCleanupHook(in.Store))
}
