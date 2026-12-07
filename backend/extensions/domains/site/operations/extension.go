// Package operations binds the site operations domain extension leaf covering
// homepage banners, partition featured placements and site-wide popups, themed
// submission contests with weighted scoring and idempotent reward settlement,
// official announcements/changelogs/help center docs, user support tickets,
// and the external status page with periodic health sampling and incidents.
package operations

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realtime"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/internal/contributions"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/internal/worker"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type Guard = httpapi.Guard
type WorkLookup = httpapi.WorkLookup
type CoinLedger = store.CoinLedger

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
	Coins        CoinLedger
	RuntimeCfg   runtimecfg.Reader
	Clock        clock.Source
}

type StoreOutputs struct {
	Store api.Store
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	st := store.New(in.Database, in.Transactions, store.Dependencies{
		Coins:      in.Coins,
		RuntimeCfg: in.RuntimeCfg,
		Clock:      in.Clock,
	})
	return StoreOutputs{Store: st}, nil
}

type RouteInputs struct {
	Routes         transport.Routes
	Store          api.Store
	RuntimeCfg     runtimecfg.Reader
	HotCache       hotcache.Factory
	Works          WorkLookup
	WriteReadiness func(context.Context) error
	Objects        objectstore.Store
	SearchIndex    search.IndexClient
	Jobs           jobs.Enqueuer
	Realtime       realtime.Broker
	Guard          Guard
	Responder      transport.Responder
	Audit          audit.Recorder
	Admission      admission.Policy
	Clock          clock.Source
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:          in.Store,
		RuntimeCfg:     in.RuntimeCfg,
		HotCache:       in.HotCache,
		Works:          in.Works,
		WriteReadiness: in.WriteReadiness,
		Objects:        in.Objects,
		SearchIndex:    in.SearchIndex,
		Jobs:           in.Jobs,
		Realtime:       in.Realtime,
		Guard:          in.Guard,
		Responder:      in.Responder,
		Audit:          in.Audit,
		Admission:      in.Admission,
		Clock:          in.Clock,
	}.Register(in.Routes)
}

type WorkerInputs struct {
	Store          api.Store
	RuntimeCfg     runtimecfg.Reader
	WriteReadiness func(context.Context) error
	Objects        objectstore.Store
	SearchIndex    search.IndexClient
	Jobs           jobs.Enqueuer
	Realtime       realtime.Broker
	Clock          clock.Source
	Handlers       jobs.HandlerSink
	Schedules      jobs.ScheduleSink
}

func RegisterWorker(in WorkerInputs) error {
	sampler := &worker.HealthSampler{
		Store:          in.Store,
		RuntimeCfg:     in.RuntimeCfg,
		WriteReadiness: in.WriteReadiness,
		Objects:        in.Objects,
		SearchIndex:    in.SearchIndex,
		Jobs:           in.Jobs,
		Realtime:       in.Realtime,
		Clock:          in.Clock,
	}
	if err := in.Handlers.AddHandler(sampler.HandlerSpec()); err != nil {
		return err
	}
	return in.Schedules.AddSchedule(sampler.ScheduleSpec())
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
