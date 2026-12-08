// Package cocreate binds the community co-creation domain extension leaf covering
// single/multi-choice text & image polls, red/blue stance PK debate arenas,
// structured questionnaires & atomic event registration with async CSV export,
// and community relay / parent-child remix lineage graphs.
package cocreate

import (
	"io"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realtime"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/internal/contributions"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/internal/worker"
)

type Guard = httpapi.Guard
type AccountDirectory = httpapi.AccountDirectory
type ProfileCards = httpapi.ProfileCards
type PurposeUpload = httpapi.PurposeUploadSigner
type EmbedLookup = httpapi.EmbedLookup
type WorkLookup = httpapi.WorkLookup
type AssetReferences = store.AssetReferences

type SetupInputs struct {
	Schemas datastore.SchemaSink
}

func RegisterSetup(in SetupInputs) error {
	return in.Schemas.AddSchema(store.Schema())
}

type SchemaInputs struct {
	Schemas runtimecfg.SchemaSink
}

func RegisterSchema(in SchemaInputs) error {
	return in.Schemas.AddSchema(config.SchemaSpec())
}

type StoreInputs struct {
	Store      datastore.Store
	Clock      clock.Source
	Random     io.Reader
	References AssetReferences
}

type StoreOutputs struct {
	Store api.Store
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	return StoreOutputs{
		Store: &store.CocreateStore{
			Store:      in.Store,
			Clock:      in.Clock,
			Random:     in.Random,
			References: in.References,
		},
	}, nil
}

type RouteInputs struct {
	Routes        transport.Routes
	Store         api.Store
	Accounts      AccountDirectory
	Profiles      ProfileCards
	PurposeUpload PurposeUpload
	Objects       objectstore.Store
	Jobs          jobs.Enqueuer
	Realtime      realtime.Publisher
	Embeds        EmbedLookup
	Works         WorkLookup
	ContentFilter contentfilter.Checker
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
		Objects:       in.Objects,
		Jobs:          in.Jobs,
		Realtime:      in.Realtime,
		Embeds:        in.Embeds,
		Works:         in.Works,
		ContentFilter: in.ContentFilter,
		RuntimeCfg:    in.RuntimeCfg,
		Guard:         in.Guard,
		Responder:     in.Responder,
		Audit:         in.Audit,
		Admission:     in.Admission,
		Clock:         in.Clock,
	}.Register(in.Routes)
}

type ExportWorkerInputs struct {
	Store      api.Store
	Objects    objectstore.Store
	RuntimeCfg runtimecfg.Reader
	Clock      clock.Source
	Handlers   jobs.HandlerSink
}

func RegisterExportWorker(in ExportWorkerInputs) error {
	runner := &worker.ExportRunner{
		Store:      in.Store,
		Objects:    in.Objects,
		RuntimeCfg: in.RuntimeCfg,
		Clock:      in.Clock,
	}
	return in.Handlers.AddHandler(runner.HandlerSpec())
}

type ContributionInputs struct {
	Store   api.Store
	Clock   clock.Source
	Targets content.TargetSink
	Embeds  content.EmbedSink
	Sources content.SearchSink
}

func RegisterContributions(in ContributionInputs) error {
	if err := in.Targets.AddTargetResolver(contributions.NewPollCommentTargetResolver(in.Store, in.Clock)); err != nil {
		return err
	}
	if err := in.Targets.AddTargetResolver(contributions.NewDebateCommentTargetResolver(in.Store, in.Clock)); err != nil {
		return err
	}
	if err := in.Targets.AddTargetResolver(contributions.NewFormCommentTargetResolver(in.Store, in.Clock)); err != nil {
		return err
	}
	if err := in.Embeds.AddEmbedResolver(contributions.NewPollEmbedResolver(in.Store)); err != nil {
		return err
	}
	if err := in.Embeds.AddEmbedResolver(contributions.NewDebateEmbedResolver(in.Store)); err != nil {
		return err
	}
	if err := in.Embeds.AddEmbedResolver(contributions.NewFormEmbedResolver(in.Store)); err != nil {
		return err
	}
	if err := in.Sources.AddSearchSource(contributions.NewSearchSource(in.Store, "poll")); err != nil {
		return err
	}
	if err := in.Sources.AddSearchSource(contributions.NewSearchSource(in.Store, "debate")); err != nil {
		return err
	}
	return in.Sources.AddSearchSource(contributions.NewSearchSource(in.Store, "form"))
}

type AssetInputs struct {
	Store datastore.Store
	Out   media.SourceSink
}

func RegisterAssets(in AssetInputs) error {
	return in.Out.AddSource(media.Source{
		ID:     "cocreate",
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
	Out   port.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	return in.Out.AddInspection(maintenance.Inspection(in.Store))
}
