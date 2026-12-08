// Package visualworks binds the illustration, serialized manga, and photography
// portfolio domain extension leaf.
package visualworks

import (
	"io"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/geoip"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/internal/contributions"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/internal/http"
	idxinspect "github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/internal/visibility"
)

type Guard = httpapi.Guard
type PurposeUploadSigner = httpapi.PurposeUploadSigner
type ImageProcessorEnqueuer = httpapi.ImageProcessorEnqueuer
type TagResolver = httpapi.TagResolver
type TopicEnsurer = httpapi.TopicEnsurer
type ProfileCards = httpapi.ProfileCards
type ContentPolicy = httpapi.ContentPolicy
type AssetReferences = store.AssetReferences
type AssetMetadataReader = store.AssetMetadataReader
type Following = visibility.Following
type BlockRelations = visibility.BlockRelations
type InteractionPrivacyReader = visibility.InteractionPrivacyReader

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
	Store        datastore.Store
	Clock        clock.Source
	Random       io.Reader
	References   AssetReferences
	AssetMeta    AssetMetadataReader
	Following    Following
	Blocking     BlockRelations
	Entitlements entitlement.Evaluator
}

func BindStore(in StoreInputs) (result api.Store, err error) {
	return &store.VisualWorkStore{
		Store:      in.Store,
		Clock:      in.Clock,
		Random:     in.Random,
		References: in.References,
		AssetMeta:  in.AssetMeta,
		Visibility: visibility.Checker{
			Following:    in.Following,
			Blocking:     in.Blocking,
			Entitlements: in.Entitlements,
		},
	}, nil
}

type RouteInputs struct {
	Routes        transport.Routes
	Store         api.Store
	Guard         Guard
	Responder     transport.Responder
	PurposeUpload PurposeUploadSigner
	AssetMeta     AssetMetadataReader
	Processing    ImageProcessorEnqueuer
	Objects       objectstore.Store
	Entitlements  entitlement.Evaluator
	Tags          TagResolver
	Topics        TopicEnsurer
	Privacy       InteractionPrivacyReader
	Profiles      ProfileCards
	Following     Following
	Blocking      BlockRelations
	ContentPolicy ContentPolicy
	ContentFilter contentfilter.Checker
	RuntimeCfg    runtimecfg.Reader
	PeerExtractor geoip.PeerExtractor
	GeoIP         geoip.Lookup
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:         in.Store,
		Guard:         in.Guard,
		Responder:     in.Responder,
		PurposeUpload: in.PurposeUpload,
		AssetMeta:     in.AssetMeta,
		Processing:    in.Processing,
		Objects:       in.Objects,
		Entitlements:  in.Entitlements,
		Tags:          in.Tags,
		Topics:        in.Topics,
		Privacy:       in.Privacy,
		Profiles:      in.Profiles,
		Following:     in.Following,
		Blocking:      in.Blocking,
		ContentPolicy: in.ContentPolicy,
		ContentFilter: in.ContentFilter,
		RuntimeCfg:    in.RuntimeCfg,
		PeerExtractor: in.PeerExtractor,
		GeoIP:         in.GeoIP,
		Audit:         in.Audit,
		Admission:     in.Admission,
		Clock:         in.Clock,
	}.Register(in.Routes)
}

type ContributionsInputs struct {
	Store             api.Store
	Following         Following
	Blocking          BlockRelations
	Entitlements      entitlement.Evaluator
	Profiles          ProfileCards
	CommentTargets    content.TargetSink
	SpaceWorks        content.SpaceSink
	EmbedResolvers    content.EmbedSink
	FeedSources       content.FeedSink
	SearchSources     content.SearchSink
	TagSources        content.TagContentSink
	ModerationTargets content.ModerationSink
	EmbedMetadata     content.EmbedMetadataSink
}

func RegisterContributions(in ContributionsInputs) error {
	chk := visibility.Checker{
		Following:    in.Following,
		Blocking:     in.Blocking,
		Entitlements: in.Entitlements,
	}
	if in.CommentTargets != nil {
		if err := in.CommentTargets.AddTargetResolver(contributions.NewCommentTargetResolver(in.Store, chk)); err != nil {
			return err
		}
	}
	if in.SpaceWorks != nil {
		if err := in.SpaceWorks.AddSpaceProvider(contributions.NewSpaceProvider(in.Store, chk)); err != nil {
			return err
		}
	}
	if in.EmbedResolvers != nil {
		if err := in.EmbedResolvers.AddEmbedResolver(contributions.NewEmbedResolver(in.Store, chk)); err != nil {
			return err
		}
	}
	if in.FeedSources != nil {
		if err := in.FeedSources.AddFeedSource(contributions.NewFeedSource(in.Store)); err != nil {
			return err
		}
	}
	if in.SearchSources != nil {
		if err := in.SearchSources.AddSearchSource(contributions.NewSearchSource(in.Store)); err != nil {
			return err
		}
	}
	if in.TagSources != nil {
		if err := in.TagSources.AddTagContentSource(contributions.NewTagContentSource(in.Store)); err != nil {
			return err
		}
	}
	if in.ModerationTargets != nil {
		if err := in.ModerationTargets.AddModerationTarget(contributions.NewModerationTarget(in.Store)); err != nil {
			return err
		}
	}
	if in.EmbedMetadata != nil {
		if err := in.EmbedMetadata.AddEmbedMetadataProvider(contributions.NewEmbedMetadataProvider(in.Store, in.Profiles)); err != nil {
			return err
		}
	}
	return nil
}

type AssetInputs struct {
	Store datastore.Store
	Out   media.SourceSink
}

func RegisterAssets(in AssetInputs) error {
	return in.Out.AddSource(media.Source{
		ID:     "visualworks",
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
	return in.Out.AddInspection(idxinspect.Inspection(in.Store))
}
