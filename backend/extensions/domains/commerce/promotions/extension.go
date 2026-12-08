// Package promotions binds the official brand sponsorship matchmaking, escrow
// settlement, mandatory commercial disclosure, and self-serve native feed
// promotion delivery domain extension leaf.
package promotions

import (
	"errors"
	"io"
	"log/slog"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/eventbus"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/internal/contributions"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/internal/http"
	promomaint "github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/internal/worker"
)

type Guard = httpapi.Guard
type Settlement = api.SettlementPort
type AccountDirectory = store.AccountDirectory
type HTTPAccountDirectory = httpapi.AccountDirectory
type ProfileCards = httpapi.ProfileCards
type PurposeUpload = httpapi.PurposeUploadSigner
type AssetReferences = store.AssetReferences
type NotificationInbox = store.NotificationInbox

// AnalyticsCollectorSink structurally matches analytics.collectors@1 without cross-leaf imports.
type AnalyticsCollectorSink interface {
	AddCollector(api.CollectorSpec) error
}

type SetupInputs struct {
	Schemas datastore.SchemaSink
}

func RegisterSetup(in SetupInputs) error {
	if in.Schemas == nil {
		return errors.New("domains.promotions.setup requires datastore schema receiver")
	}
	return in.Schemas.AddSchema(store.Schema())
}

type SchemaInputs struct {
	Schemas runtimecfg.SchemaSink
}

func RegisterSchema(in SchemaInputs) error {
	if in.Schemas == nil {
		return errors.New("domains.promotions.schema requires runtimecfg schema sink")
	}
	return in.Schemas.AddSchema(config.SchemaSpec())
}

type StoreInputs struct {
	Store         datastore.Store
	Events        eventbus.Publisher
	Settlement    Settlement
	Accounts      AccountDirectory
	AssetRefs     AssetReferences
	Notifications NotificationInbox
	RuntimeCfg    runtimecfg.Reader
	HotCache      hotcache.Factory
	Clock         clock.Source
	Random        io.Reader
}

type StoreOutputs struct {
	Store        api.Store
	FeedInjector api.FeedPromotionInjector
	Disclosures  api.DisclosureReader
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	st, err := store.New(in.Store, store.Dependencies{
		Events:        in.Events,
		Settlement:    in.Settlement,
		Accounts:      in.Accounts,
		AssetRefs:     in.AssetRefs,
		Notifications: in.Notifications,
		RuntimeCfg:    in.RuntimeCfg,
		HotCache:      in.HotCache,
		Clock:         in.Clock,
		Random:        in.Random,
	})
	if err != nil {
		return StoreOutputs{}, err
	}
	return StoreOutputs{
		Store:        st,
		FeedInjector: st,
		Disclosures:  st,
	}, nil
}

type RouteInputs struct {
	Routes        transport.Routes
	Store         api.Store
	Accounts      HTTPAccountDirectory
	Profiles      ProfileCards
	PurposeUpload PurposeUpload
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
		Accounts:      in.Accounts,
		Profiles:      in.Profiles,
		PurposeUpload: in.PurposeUpload,
		RuntimeCfg:    in.RuntimeCfg,
		Guard:         in.Guard,
		Responder:     in.Responder,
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
	if in.Store == nil || in.Handlers == nil || in.Schedules == nil {
		return errors.New("domains.promotions.worker requires store, handlers, and schedules sinks")
	}
	w := worker.AutoAcceptWorker{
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

type AnalyticsInputs struct {
	Store      api.Store
	Collectors AnalyticsCollectorSink
}

func RegisterAnalytics(in AnalyticsInputs) error {
	if in.Collectors == nil {
		return errors.New("domains.promotions.analytics requires analytics collector sink")
	}
	return in.Collectors.AddCollector(contributions.NewAnalyticsCollector(in.Store))
}

type AssetInputs struct {
	Store datastore.Store
	Out   media.SourceSink
}

func RegisterAssets(in AssetInputs) error {
	if in.Out == nil {
		return errors.New("domains.promotions.assets requires media source sink")
	}
	return in.Out.AddSource(media.Source{
		ID:     "promotions",
		Reader: store.AssetReader{Store: in.Store},
	})
}

type ExportInputs struct {
	Store   api.Store
	Sources content.ExportSink
}

func RegisterExport(in ExportInputs) error {
	if in.Sources == nil {
		return errors.New("domains.promotions.export requires export sink")
	}
	return in.Sources.AddExportSource(contributions.NewExportSource(in.Store))
}

type CleanupInputs struct {
	Store api.Store
	Hooks content.CleanupSink
}

func RegisterCleanup(in CleanupInputs) error {
	if in.Hooks == nil {
		return errors.New("domains.promotions.cleanup requires cleanup sink")
	}
	return in.Hooks.AddCleanupHook(contributions.NewCleanupHook(in.Store))
}

type InspectionInputs struct {
	Store datastore.Store
	Out   maintenance.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	if in.Out == nil {
		return errors.New("domains.promotions.index-inspections requires inspection sink")
	}
	return in.Out.AddInspection(promomaint.Inspection(in.Store))
}
