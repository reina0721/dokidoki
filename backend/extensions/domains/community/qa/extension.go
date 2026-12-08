// Package qa binds the structured Q&A community, bounty escrow adoption and
// timeout proportional auto-split, one-question multi-answer revisions, Wilson
// weighted ranking, and low-quality collapse domain extension leaf.
package qa

import (
	"io"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	maintenanceport "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/bounty"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/contributions"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/markdown"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/worker"
)

type Guard = httpapi.Guard
type CoinEscrow = httpapi.CoinEscrow
type NotificationInbox = httpapi.NotificationInbox
type TopicEnsurer = httpapi.TopicEnsurer
type TagResolver = httpapi.TagResolver
type AccountDirectory = httpapi.AccountDirectory
type ProfileCards = httpapi.ProfileCards
type InteractionPrivacy = httpapi.InteractionPrivacyReader
type Following = httpapi.Following
type MutualChecker = httpapi.MutualChecker
type Blocking = httpapi.BlockingRelations
type ContentPolicy = httpapi.ContentPolicy
type PurposeUpload = httpapi.PurposeUploadSigner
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

func BindStore(in StoreInputs) (result api.Store, err error) {
	return &store.QAStore{
		Store:      in.Store,
		Clock:      in.Clock,
		Random:     in.Random,
		References: in.References,
	}, nil
}

type RouteInputs struct {
	Routes        transport.Routes
	Store         api.Store
	Guard         Guard
	Responder     transport.Responder
	RuntimeCfg    runtimecfg.Reader
	ContentFilter contentfilter.Checker
	Escrow        CoinEscrow
	Jobs          jobs.Enqueuer
	Notifications NotificationInbox
	Topics        TopicEnsurer
	Tags          TagResolver
	Accounts      AccountDirectory
	Profiles      ProfileCards
	Privacy       InteractionPrivacy
	Following     Following
	Mutual        MutualChecker
	Blocking      Blocking
	ContentPolicy ContentPolicy
	PurposeUpload PurposeUpload
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:         in.Store,
		Markdown:      markdown.New(),
		Guard:         in.Guard,
		Responder:     in.Responder,
		RuntimeCfg:    in.RuntimeCfg,
		ContentFilter: in.ContentFilter,
		Escrow:        in.Escrow,
		Jobs:          in.Jobs,
		Notifications: in.Notifications,
		Topics:        in.Topics,
		Tags:          in.Tags,
		Accounts:      in.Accounts,
		Profiles:      in.Profiles,
		Privacy:       in.Privacy,
		Following:     in.Following,
		Mutual:        in.Mutual,
		Blocking:      in.Blocking,
		ContentPolicy: in.ContentPolicy,
		PurposeUpload: in.PurposeUpload,
		Audit:         in.Audit,
		Admission:     in.Admission,
		Clock:         in.Clock,
	}.Register(in.Routes)
}

type WorkerInputs struct {
	Store         api.Store
	RuntimeCfg    runtimecfg.Reader
	Escrow        CoinEscrow
	Notifications NotificationInbox
	Clock         clock.Source
	Handlers      jobs.HandlerSink
	Schedules     jobs.ScheduleSink
}

func RegisterWorker(in WorkerInputs) error {
	eng := bounty.Engine{
		Store:         in.Store,
		RuntimeCfg:    in.RuntimeCfg,
		Escrow:        in.Escrow,
		Notifications: in.Notifications,
		Clock:         in.Clock,
	}
	if err := in.Handlers.AddHandler(worker.BountyExpireHandler(eng)); err != nil {
		return err
	}
	if err := in.Handlers.AddHandler(worker.BountySweepHandler(eng)); err != nil {
		return err
	}
	return in.Schedules.AddSchedule(worker.BountySweepSchedule())
}

type ContributionsInputs struct {
	Escrow         CoinEscrow
	Store          api.Store
	Blocking       Blocking
	Clock          clock.Source
	CommentTargets content.TargetSink
	Space          content.SpaceSink
	Embeds         content.EmbedSink
	Feed           content.FeedSink
	Search         content.SearchSink
	TagContent     content.TagContentSink
	Moderation     content.ModerationSink
}

func RegisterContributions(in ContributionsInputs) error {
	if err := in.CommentTargets.AddTargetResolver(contributions.NewQuestionCommentTargetResolver(in.Store, in.Blocking)); err != nil {
		return err
	}
	if err := in.CommentTargets.AddTargetResolver(contributions.NewAnswerCommentTargetResolver(in.Store, in.Blocking)); err != nil {
		return err
	}
	if err := in.Space.AddSpaceProvider(contributions.NewSpaceProvider(in.Store)); err != nil {
		return err
	}
	if err := in.Embeds.AddEmbedResolver(contributions.NewQuestionEmbedResolver(in.Store)); err != nil {
		return err
	}
	if err := in.Embeds.AddEmbedResolver(contributions.NewAnswerEmbedResolver(in.Store)); err != nil {
		return err
	}
	if err := in.Feed.AddFeedSource(contributions.NewFeedSource(in.Store)); err != nil {
		return err
	}
	if err := in.Search.AddSearchSource(contributions.NewSearchSource(in.Store)); err != nil {
		return err
	}
	if err := in.TagContent.AddTagContentSource(contributions.NewTagContentSource(in.Store)); err != nil {
		return err
	}
	if err := in.Moderation.AddModerationTarget(contributions.NewQuestionModerationTarget(in.Store, in.Clock, in.Escrow)); err != nil {
		return err
	}
	return in.Moderation.AddModerationTarget(contributions.NewAnswerModerationTarget(in.Store, in.Clock))
}

type AssetInputs struct {
	Store datastore.Store
	Out   media.SourceSink
}

func RegisterAssets(in AssetInputs) error {
	return in.Out.AddSource(media.Source{
		ID:     "qa",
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
	Out   maintenanceport.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	return in.Out.AddInspection(maintenance.Inspection(in.Store))
}
