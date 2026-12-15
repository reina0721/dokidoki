// Package storefront binds the platform VIP subscription, paid columns/video
// courses/PPV, digital decoration mall with co-brand creator splits, and
// creator merch/digital goods showcase domain extension leaf.
package storefront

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
	"github.com/reina0721/dokidoki/backend/contracts/infra/eventbus"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/internal/contributions"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/internal/http"
	storemaint "github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/internal/worker"
)

type Guard = httpapi.Guard
type SettlementPort = api.SettlementPort
type DecorationGrantPort = api.DecorationGrantPort
type CoinLedgerPort = api.CoinLedgerPort
type AnalyticsCollectorSink = api.AnalyticsCollectorSink
type AccountDirectory = api.AccountDirectory
type ProfileCards = api.ProfileCards
type PurposeUploadSigner = api.PurposeUploadSigner
type AssetReferences = api.AssetReferences
type NotificationInbox = api.NotificationInbox

type SetupInputs struct {
	Schemas datastore.SchemaSink
}

func RegisterSetup(in SetupInputs) error {
	if in.Schemas == nil {
		return errors.New("domains.storefront.setup requires datastore schema receiver")
	}
	return in.Schemas.AddSchema(store.Schema())
}

type SchemaInputs struct {
	Schemas runtimecfg.SchemaSink
}

func RegisterSchema(in SchemaInputs) error {
	return in.Schemas.AddSchema(config.SchemaSpec())
}

type StoreInputs struct {
	Store         datastore.Store
	Events        eventbus.Publisher
	Settlement    SettlementPort
	Decorations   DecorationGrantPort
	Coins         CoinLedgerPort
	References    AssetReferences
	Objects       objectstore.Store
	Accounts      AccountDirectory
	Notifications NotificationInbox
	Jobs          jobs.Enqueuer
	RuntimeCfg    runtimecfg.Reader
	Clock         clock.Source
	Random        io.Reader
}

type StoreOutputs struct {
	Store api.Store
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	st, err := store.New(in.Store, store.Dependencies{
		Events:        in.Events,
		Settlement:    in.Settlement,
		Decorations:   in.Decorations,
		Coins:         in.Coins,
		References:    in.References,
		Objects:       in.Objects,
		Accounts:      in.Accounts,
		Notifications: in.Notifications,
		Jobs:          in.Jobs,
		RuntimeCfg:    in.RuntimeCfg,
		Clock:         in.Clock,
		Random:        in.Random,
	})
	if err != nil {
		return StoreOutputs{}, err
	}
	return StoreOutputs{Store: st}, nil
}

type EntitlementProviderInputs struct {
	Store      datastore.Store
	RuntimeCfg runtimecfg.Reader
	Clock      clock.Source
	Providers  entitlement.ProviderSink
}

func RegisterEntitlementProvider(in EntitlementProviderInputs) error {
	st, err := store.New(in.Store, store.Dependencies{
		RuntimeCfg: in.RuntimeCfg,
		Clock:      in.Clock,
	})
	if err != nil {
		return err
	}
	return in.Providers.AddEntitlementProvider(contributions.NewEntitlementProvider(st, in.RuntimeCfg, in.Clock))
}

type RouteInputs struct {
	Routes        transport.Routes
	Store         api.Store
	Accounts      AccountDirectory
	Profiles      ProfileCards
	PurposeUpload PurposeUploadSigner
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
	w := &worker.StorefrontWorker{
		Store:      in.Store,
		RuntimeCfg: in.RuntimeCfg,
		Clock:      in.Clock,
		Logger:     in.Logger,
	}
	for _, spec := range w.HandlerSpecs() {
		if err := in.Handlers.AddHandler(spec); err != nil {
			return err
		}
	}
	for _, spec := range worker.ScheduleSpecs() {
		if err := in.Schedules.AddSchedule(spec); err != nil {
			return err
		}
	}
	return nil
}

type AnalyticsInputs struct {
	Store      api.Store
	Collectors AnalyticsCollectorSink
}

func RegisterAnalytics(in AnalyticsInputs) error {
	return in.Collectors.AddCollector(contributions.NewAnalyticsCollector(in.Store))
}

type AssetInputs struct {
	Store datastore.Store
	Out   media.SourceSink
}

func RegisterAssets(in AssetInputs) error {
	return in.Out.AddSource(media.Source{
		ID:     "storefront",
		Reader: store.AssetReader{Store: in.Store},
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

type InspectionInputs struct {
	Store datastore.Store
	Out   maintenance.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	return in.Out.AddInspection(storemaint.Inspection(in.Store))
}
