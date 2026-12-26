// Package circles binds the interest circles, Tieba-style forums, sub-flairs,
// structured post templates, autonomous moderation, daily check-ins, and essence
// knowledge base domain extension leaf.
package circles

import (
	"io"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/geoip"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/internal/contributions"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/internal/store"
)

type Guard = httpapi.Guard
type AccountDirectory = httpapi.AccountDirectory
type ProfileCards = httpapi.ProfileCards
type PurposeUpload = httpapi.PurposeUploadSigner
type PatternClassifier = httpapi.PatternClassifier
type ContentPolicy = httpapi.ContentPolicy
type TagResolver = httpapi.TagResolver
type ArticleBoard = httpapi.ArticleBoard
type Blocking = contributions.BlockingRelations
type AssetReferences = store.AssetReferences

type SetupInputs struct {
	Schemas datastore.SchemaSink
}

func RegisterSetup(in SetupInputs) error {
	return in.Schemas.AddSchema(store.Schema())
}

type StoreInputs struct {
	Store      datastore.Store
	Clock      clock.Source
	Random     io.Reader
	References AssetReferences
}

type StoreOutputs struct {
	Store api.DirectoryStore
	Venue api.VenueInspector
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	st := &store.CircleStore{
		Store:      in.Store,
		Clock:      in.Clock,
		Random:     in.Random,
		References: in.References,
	}
	return StoreOutputs{
		Store: st,
		Venue: st,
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
	ArticleBoard  ArticleBoard
	Guard         Guard
	Responder     transport.Responder
	RuntimeCfg    runtimecfg.Reader
	ContentFilter contentfilter.Checker
	Patterns      PatternClassifier
	Accounts      AccountDirectory
	Profiles      ProfileCards
	ContentPolicy ContentPolicy
	Tags          TagResolver
	PurposeUpload PurposeUpload
	PeerExtractor geoip.PeerExtractor
	GeoIP         geoip.Lookup
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:         in.Store,
		ArticleBoard:  in.ArticleBoard,
		Guard:         in.Guard,
		Responder:     in.Responder,
		RuntimeCfg:    in.RuntimeCfg,
		ContentFilter: in.ContentFilter,
		Patterns:      in.Patterns,
		Accounts:      in.Accounts,
		Profiles:      in.Profiles,
		ContentPolicy: in.ContentPolicy,
		Tags:          in.Tags,
		PurposeUpload: in.PurposeUpload,
		PeerExtractor: in.PeerExtractor,
		GeoIP:         in.GeoIP,
		Audit:         in.Audit,
		Admission:     in.Admission,
		Clock:         in.Clock,
	}.Register(in.Routes)
}

type SpaceInputs struct {
	Store      api.Store
	Space      content.SpaceSink
	Embeds     content.EmbedSink
	TagSources content.TagContentSink
}

func RegisterSpace(in SpaceInputs) error {
	if in.Space != nil {
		if err := in.Space.AddSpaceProvider(contributions.NewSpaceProvider(in.Store)); err != nil {
			return err
		}
	}
	if in.Embeds != nil {
		if err := in.Embeds.AddEmbedResolver(contributions.NewCircleEmbedResolver(in.Store)); err != nil {
			return err
		}
		if err := in.Embeds.AddEmbedResolver(contributions.NewPostEmbedResolver(in.Store)); err != nil {
			return err
		}
	}
	if in.TagSources != nil {
		if err := in.TagSources.AddTagContentSource(contributions.NewTagContentSource(in.Store)); err != nil {
			return err
		}
	}
	return nil
}

type CommentTargetInputs struct {
	Store        api.Store
	ArticleBoard ArticleBoard
	Blocking     Blocking
	Clock        clock.Source
	Targets      content.TargetSink
}

func RegisterCommentTarget(in CommentTargetInputs) error {
	return in.Targets.AddTargetResolver(contributions.NewCommentTargetResolver(in.Store, in.ArticleBoard, in.Blocking, in.Clock))
}

type EmbedMetadataInputs struct {
	Store    api.Store
	Metadata content.EmbedMetadataSink
}

func RegisterEmbedMetadata(in EmbedMetadataInputs) error {
	if err := in.Metadata.AddEmbedMetadataProvider(contributions.NewCircleEmbedMetadataProvider(in.Store)); err != nil {
		return err
	}
	return in.Metadata.AddEmbedMetadataProvider(contributions.NewPostEmbedMetadataProvider(in.Store))
}

type AssetInputs struct {
	Store datastore.Store
	Out   media.SourceSink
}

func RegisterAssets(in AssetInputs) error {
	return in.Out.AddSource(media.Source{
		ID:     "circles",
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

type FeedSourceInputs struct {
	Store   api.Store
	Sources content.FeedSink
}

func RegisterFeedSource(in FeedSourceInputs) error {
	return in.Sources.AddFeedSource(contributions.NewFeedSource(in.Store))
}

type SearchSourceInputs struct {
	Store   api.Store
	Sources content.SearchSink
}

func RegisterSearchSource(in SearchSourceInputs) error {
	return in.Sources.AddSearchSource(contributions.NewSearchSource(in.Store))
}

type ModerationTargetInputs struct {
	Store   api.Store
	Targets content.ModerationSink
}

func RegisterModerationTarget(in ModerationTargetInputs) error {
	return in.Targets.AddModerationTarget(contributions.NewModerationTarget(in.Store))
}
