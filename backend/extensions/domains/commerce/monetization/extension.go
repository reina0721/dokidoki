// Package monetization binds the creator monetization, internal commerce settlement core,
// and unified cross-leaf entitlement aggregator domain extension leaf.
package monetization

import (
	"errors"
	"log/slog"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/billing"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/eventbus"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	maintenanceport "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/internal/checkout"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/internal/contributions"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/internal/entitlements"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/internal/worker"
)

type Guard = httpapi.Guard
type AccountDirectory = httpapi.AccountDirectory
type ProfileCards = httpapi.ProfileCards
type TrustSignalReader = store.TrustSignalReader
type VideoAccessReader = store.VideoAccessReader
type NotificationInbox = store.NotificationInbox
type EntitlementProviders = entitlements.Providers
type AnalyticsCollectorSpec = contributions.AnalyticsCollectorSpec

// AnalyticsCollectorSink structurally matches analytics.collectors@1 without importing domains.analytics.
type AnalyticsCollectorSink interface {
	AddCollector(AnalyticsCollectorSpec) error
}

// NewEntitlementProviders constructs the passive contribution receiver for commerce.entitlement-providers@1.
func NewEntitlementProviders() *EntitlementProviders {
	return entitlements.NewProviders()
}

type SetupInputs struct {
	Schemas datastore.SchemaSink
}

func RegisterSetup(in SetupInputs) error {
	if in.Schemas == nil {
		return errors.New("domains.monetization.setup requires datastore schema receiver")
	}
	return in.Schemas.AddSchema(store.Schema())
}

type SchemaInputs struct {
	Schemas runtimecfg.SchemaSink
}

func RegisterSchema(in SchemaInputs) error {
	if in.Schemas == nil {
		return errors.New("domains.monetization.schema requires runtimecfg schema sink")
	}
	return in.Schemas.AddSchema(config.SchemaSpec())
}

type StoreInputs struct {
	Store         datastore.Store
	Events        eventbus.Publisher
	RuntimeCfg    runtimecfg.Reader
	TrustSignals  TrustSignalReader
	Videos        VideoAccessReader
	Notifications NotificationInbox
	Clock         clock.Source
}

type StoreOutputs struct {
	Store      api.Store
	Settlement api.SettlementPort
	Checkout   billing.CheckoutProvider
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	st := store.New(in.Store, store.Dependencies{
		Events:        in.Events,
		RuntimeCfg:    in.RuntimeCfg,
		TrustSignals:  in.TrustSignals,
		Videos:        in.Videos,
		Notifications: in.Notifications,
		Clock:         in.Clock,
	})
	adapter := &checkout.Adapter{
		RuntimeCfg: in.RuntimeCfg,
		Clock:      in.Clock,
	}
	return StoreOutputs{
		Store:      st,
		Settlement: st,
		Checkout:   adapter,
	}, nil
}

type EntitlementsInputs struct {
	Store     datastore.Store
	Providers *EntitlementProviders
	Clock     clock.Source
}

func BindEntitlements(in EntitlementsInputs) (result entitlement.Evaluator, err error) {
	providers := in.Providers
	if providers == nil {
		providers = NewEntitlementProviders()
	}
	var reader entitlements.SponsorshipReader
	if in.Store != nil {
		reader = store.New(in.Store, store.Dependencies{Clock: in.Clock})
	}
	return &entitlements.Aggregator{
		Store:     reader,
		Providers: providers.Seal(),
		Clock:     in.Clock,
	}, nil
}

type RouteInputs struct {
	Routes     transport.Routes
	Store      api.Store
	Checkout   billing.CheckoutProvider
	Accounts   AccountDirectory
	Profiles   ProfileCards
	RuntimeCfg runtimecfg.Reader
	Guard      Guard
	Responder  transport.Responder
	Audit      audit.Recorder
	Admission  admission.Policy
	Clock      clock.Source
}

func RegisterHTTP(in RouteInputs) error {
	if in.Routes == nil || in.Guard == nil {
		return errors.New("domains.monetization.http requires routes and guard")
	}
	return httpapi.Handlers{
		Store:      in.Store,
		Checkout:   in.Checkout,
		Accounts:   in.Accounts,
		Profiles:   in.Profiles,
		RuntimeCfg: in.RuntimeCfg,
		Guard:      in.Guard,
		Responder:  in.Responder,
		Audit:      in.Audit,
		Admission:  in.Admission,
		Clock:      in.Clock,
	}.Register(in.Routes)
}

type WorkerInputs struct {
	Store     api.Store
	Clock     clock.Source
	Logger    *slog.Logger
	Handlers  jobs.HandlerSink
	Schedules jobs.ScheduleSink
}

func RegisterWorker(in WorkerInputs) error {
	if in.Handlers == nil || in.Schedules == nil {
		return errors.New("domains.monetization.worker requires handlers and schedules sinks")
	}
	w := worker.MonetizationWorker{
		Store:  in.Store,
		Clock:  in.Clock,
		Logger: in.Logger,
	}
	if err := in.Handlers.AddHandler(w.SponsorshipSweepHandlerSpec()); err != nil {
		return err
	}
	if err := in.Handlers.AddHandler(w.IncentiveSettlementHandlerSpec()); err != nil {
		return err
	}
	if err := in.Schedules.AddSchedule(worker.SponsorshipSweepScheduleSpec()); err != nil {
		return err
	}
	return in.Schedules.AddSchedule(worker.IncentiveSettlementScheduleSpec())
}

type AnalyticsInputs struct {
	Store      api.Store
	Collectors AnalyticsCollectorSink
}

func RegisterAnalytics(in AnalyticsInputs) error {
	if in.Collectors == nil {
		return errors.New("domains.monetization.analytics requires collectors sink")
	}
	return in.Collectors.AddCollector(contributions.NewAnalyticsCollector(in.Store))
}

type ExportInputs struct {
	Store   api.Store
	Sources content.ExportSink
}

func RegisterExport(in ExportInputs) error {
	if in.Sources == nil {
		return errors.New("domains.monetization.export requires export source sink")
	}
	return in.Sources.AddExportSource(contributions.NewExportSource(in.Store))
}

type CleanupInputs struct {
	Store api.Store
	Clock clock.Source
	Hooks content.CleanupSink
}

func RegisterCleanup(in CleanupInputs) error {
	if in.Hooks == nil {
		return errors.New("domains.monetization.cleanup requires cleanup hook sink")
	}
	return in.Hooks.AddCleanupHook(contributions.NewCleanupHook(in.Store, in.Clock))
}

type InspectionInputs struct {
	Store datastore.Store
	Out   maintenanceport.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	if in.Out == nil {
		return errors.New("domains.monetization.index-inspections requires inspection sink")
	}
	return in.Out.AddInspection(maintenance.Inspection(in.Store))
}
