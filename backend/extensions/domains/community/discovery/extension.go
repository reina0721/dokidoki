// Package discovery binds the two-level channel partitions, personalized For-You
// recommendation feed, similar content recall, real-time negative feedback,
// time-decay multi-window leaderboards, newbie cold-start pool, editorial weekly picks,
// hourly surging chart, and GeoHash/city-code nearby discovery domain extension leaf.
package discovery

import (
	"errors"
	"io"
	"log/slog"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/contributions"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/worker"
)

type Guard = httpapi.Guard
type ContentPolicy = httpapi.ContentPolicy
type TagResolver = httpapi.TagResolver
type FeedPromotionInjector = httpapi.FeedPromotionInjector
type PreferencesReader = httpapi.PreferencesReader
type AccountDirectory = httpapi.AccountDirectory
type ProfileCards = httpapi.ProfileCards

type SetupInputs struct {
	Schemas datastore.SchemaSink
}

func RegisterSetup(in SetupInputs) error {
	return in.Schemas.AddSchema(store.Schema())
}

type StoreInputs struct {
	Store  datastore.Store
	Clock  clock.Source
	Random io.Reader
}

type StoreOutputs struct {
	Store      api.Store
	Partitions api.Partitions
	Catalog    api.Catalog
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	st := &store.DiscoveryStore{
		Store:  in.Store,
		Clock:  in.Clock,
		Random: in.Random,
	}
	return StoreOutputs{
		Store:      st,
		Partitions: st,
		Catalog:    st,
	}, nil
}

type SchemaInputs struct {
	Schemas runtimecfg.SchemaSink
}

func RegisterSchema(in SchemaInputs) error {
	return in.Schemas.AddSchema(config.SchemaSpec())
}

type RouteInputs struct {
	Routes        transport.Routes
	Store         api.Store
	Guard         Guard
	Responder     transport.Responder
	RuntimeCfg    runtimecfg.Reader
	HotCache      hotcache.Factory
	ContentPolicy ContentPolicy
	Tags          TagResolver
	Promotions    FeedPromotionInjector
	Entitlements  entitlement.Evaluator
	Preferences   PreferencesReader
	Accounts      AccountDirectory
	Profiles      ProfileCards
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:         in.Store,
		Guard:         in.Guard,
		Responder:     in.Responder,
		RuntimeCfg:    in.RuntimeCfg,
		HotCache:      in.HotCache,
		ContentPolicy: in.ContentPolicy,
		Tags:          in.Tags,
		Promotions:    in.Promotions,
		Entitlements:  in.Entitlements,
		Preferences:   in.Preferences,
		Accounts:      in.Accounts,
		Profiles:      in.Profiles,
		Audit:         in.Audit,
		Admission:     in.Admission,
		Clock:         in.Clock,
	}.Register(in.Routes)
}

type WorkerInputs struct {
	Store      api.Store
	RuntimeCfg runtimecfg.Reader
	Clock      clock.Source
	Logger     *slog.Logger
	Handlers   jobs.HandlerSink
	Schedules  jobs.ScheduleSink
}

func RegisterWorker(in WorkerInputs) error {
	if in.Handlers == nil || in.Schedules == nil {
		return errors.New("domains.discovery.worker requires handlers and schedules sinks")
	}
	w := worker.RankingsWorker{
		Store:      in.Store,
		RuntimeCfg: in.RuntimeCfg,
		Clock:      in.Clock,
		Logger:     in.Logger,
	}
	if err := in.Handlers.AddHandler(w.HandlerSpec()); err != nil {
		return err
	}
	return in.Schedules.AddSchedule(worker.ScheduleSpec())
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
