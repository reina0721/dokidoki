// Package articles binds the unified community articles, circle discussions,
// rich AST/Markdown dual-mode document kernel, isolated working drafts,
// controlled attachments, collaborator handshake, serialized anthologies,
// immutable revision history, diff comparison, and reader errata domain leaf.
package articles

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
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/contributions"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/richtext"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/unlock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/viewcount"
)

type Guard = httpapi.Guard
type AccountDirectory = httpapi.AccountDirectory
type ProfileCards = httpapi.ProfileCards
type InteractionPrivacy = httpapi.InteractionPrivacyReader
type Following = httpapi.Following
type Blocking = httpapi.BlockingRelations
type ContentPolicy = httpapi.ContentPolicy
type TagResolver = httpapi.TagResolver
type DisclosureReader = httpapi.DisclosureReader
type PurposeUpload = httpapi.PurposeUploadSigner
type EmbedLookup = httpapi.EmbedLookup
type CircleVenue = httpapi.CircleVenue
type PartitionValidator = httpapi.PartitionValidator
type AssetReferences = store.AssetReferences
type SearchIndexer = store.SearchIndexer
type DiscoveryCatalog = store.DiscoveryCatalog
type TopicEnsurer = store.TopicEnsurer
type NotificationInbox = store.NotificationInbox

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
	Store         datastore.Store
	Clock         clock.Source
	Random        io.Reader
	References    AssetReferences
	Venue         CircleVenue
	Search        SearchIndexer
	Discovery     DiscoveryCatalog
	Topics        TopicEnsurer
	Notifications NotificationInbox
	Following     Following
	Blocking      Blocking
	Entitlements  entitlement.Evaluator
}

type StoreOutputs struct {
	Store       api.Store
	Resolver    api.Resolver
	CircleBoard api.CircleBoard
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	signer := unlock.NewSigner(in.Random)
	st := &store.ArticleStore{
		Store:         in.Store,
		Clock:         in.Clock,
		Random:        in.Random,
		References:    in.References,
		Venue:         in.Venue,
		Search:        in.Search,
		Discovery:     in.Discovery,
		Topics:        in.Topics,
		Notifications: in.Notifications,
		Following:     in.Following,
		Blocking:      in.Blocking,
		Entitlements:  in.Entitlements,
		Richtext:      richtext.New(),
		UnlockSigner:  signer,
		UnlockVerifier: func(token, articleID, passwordHash string, now int64) bool {
			if now <= 0 {
				now = clock.Now(in.Clock).UnixMilli()
			}
			return signer.Verify(token, articleID, passwordHash, now)
		},
	}
	return StoreOutputs{
		Store:       st,
		Resolver:    st,
		CircleBoard: st,
	}, nil
}

type ViewsInputs struct {
	Store    api.Store
	Clock    clock.Source
	HotCache hotcache.Factory
	Units    spi.UnitSink
}

func BindViews(in ViewsInputs) (result api.ViewCounter, err error) {
	var dedupNS hotcache.Namespace
	if in.HotCache != nil {
		dedupNS, err = in.HotCache.Namespace(hotcache.Spec{
			Name:       viewcount.DedupNamespaceName,
			MaxEntries: viewcount.DefaultMaxDedupEntries,
			DefaultTTL: viewcount.DefaultDedupWindow,
		})
		if err != nil {
			return nil, err
		}
	}
	buf := viewcount.New(in.Store, in.Clock, dedupNS, viewcount.Settings{})
	if in.Units != nil {
		if err := in.Units.Add(buf.Unit("domains.articles.views")); err != nil {
			return nil, err
		}
	}
	return buf, nil
}

type RouteInputs struct {
	Routes        transport.Routes
	Store         api.Store
	Views         api.ViewCounter
	Guard         Guard
	Responder     transport.Responder
	RuntimeCfg    runtimecfg.Reader
	ContentFilter contentfilter.Checker
	Objects       objectstore.Store
	Venue         CircleVenue
	Partitions    PartitionValidator
	Accounts      AccountDirectory
	Profiles      ProfileCards
	Privacy       InteractionPrivacy
	Following     Following
	Blocking      Blocking
	ContentPolicy ContentPolicy
	Entitlements  entitlement.Evaluator
	Tags          TagResolver
	Disclosures   DisclosureReader
	PurposeUpload PurposeUpload
	EmbedLookup   EmbedLookup
	PeerExtractor geoip.PeerExtractor
	GeoIP         geoip.Lookup
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
	Random        io.Reader
}

func RegisterHTTP(in RouteInputs) error {
	var signer *unlock.Signer
	if as, ok := in.Store.(*store.ArticleStore); ok && as.UnlockSigner != nil {
		signer = as.UnlockSigner
	}
	return httpapi.Handlers{
		Store:         in.Store,
		Views:         in.Views,
		Richtext:      richtext.New(),
		UnlockSigner:  signer,
		Guard:         in.Guard,
		Responder:     in.Responder,
		RuntimeCfg:    in.RuntimeCfg,
		ContentFilter: in.ContentFilter,
		Objects:       in.Objects,
		Venue:         in.Venue,
		Partitions:    in.Partitions,
		Accounts:      in.Accounts,
		Profiles:      in.Profiles,
		Privacy:       in.Privacy,
		Following:     in.Following,
		Blocking:      in.Blocking,
		ContentPolicy: in.ContentPolicy,
		Entitlements:  in.Entitlements,
		Tags:          in.Tags,
		Disclosures:   in.Disclosures,
		PurposeUpload: in.PurposeUpload,
		EmbedLookup:   in.EmbedLookup,
		PeerExtractor: in.PeerExtractor,
		GeoIP:         in.GeoIP,
		Audit:         in.Audit,
		Admission:     in.Admission,
		Clock:         in.Clock,
		Random:        in.Random,
	}.Register(in.Routes)
}

type SpaceInputs struct {
	Store        api.Store
	Following    Following
	Entitlements entitlement.Evaluator
	Venue        CircleVenue
	Space        content.SpaceSink
	Embeds       content.EmbedSink
	TagSources   content.TagContentSink
}

func RegisterSpace(in SpaceInputs) error {
	if in.Space != nil {
		if err := in.Space.AddSpaceProvider(contributions.NewSpaceProvider(in.Store, in.Following, in.Entitlements, in.Venue)); err != nil {
			return err
		}
	}
	if in.Embeds != nil {
		if err := in.Embeds.AddEmbedResolver(contributions.NewEmbedResolver(in.Store, in.Following, in.Entitlements, in.Venue)); err != nil {
			return err
		}
		if err := in.Embeds.AddEmbedResolver(contributions.NewAnthologyEmbedResolver(in.Store)); err != nil {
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
	Following    Following
	Blocking     Blocking
	Entitlements entitlement.Evaluator
	Venue        CircleVenue
	Clock        clock.Source
	Targets      content.TargetSink
}

func RegisterCommentTarget(in CommentTargetInputs) error {
	var unlockVerify func(token, articleID, passwordHash string, now int64) bool
	if as, ok := in.Store.(*store.ArticleStore); ok && as.UnlockSigner != nil {
		signer := as.UnlockSigner
		unlockVerify = func(token, articleID, passwordHash string, now int64) bool {
			if now <= 0 {
				now = clock.Now(in.Clock).UnixMilli()
			}
			return signer.Verify(token, articleID, passwordHash, now)
		}
	}
	if err := in.Targets.AddTargetResolver(contributions.NewCommentTargetResolverForType("article", in.Store, in.Following, in.Blocking, in.Entitlements, unlockVerify, in.Venue)); err != nil {
		return err
	}
	return in.Targets.AddTargetResolver(contributions.NewCommentTargetResolverForType("post", in.Store, in.Following, in.Blocking, in.Entitlements, unlockVerify, in.Venue))
}

type EmbedMetadataInputs struct {
	Store    api.Store
	Metadata content.EmbedMetadataSink
}

func RegisterEmbedMetadata(in EmbedMetadataInputs) error {
	if err := in.Metadata.AddEmbedMetadataProvider(contributions.NewArticleEmbedMetadataProvider(in.Store)); err != nil {
		return err
	}
	return in.Metadata.AddEmbedMetadataProvider(contributions.NewAnthologyEmbedMetadataProvider(in.Store))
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

type PublishHookInputs struct {
	Store api.Store
	Hooks content.PublishHookSink
}

func RegisterPublishHook(in PublishHookInputs) error {
	return in.Hooks.AddPublishHook(contributions.NewPublishHook(in.Store))
}

type SyndicationInputs struct {
	Store   api.Store
	Sources content.SyndicationSink
}

func RegisterSyndication(in SyndicationInputs) error {
	for _, scope := range []string{"user", "anthology", "circle"} {
		if err := in.Sources.AddSyndicationSource(contributions.NewSyndicationSource(scope, in.Store)); err != nil {
			return err
		}
	}
	return nil
}

type RollbackHookInputs struct {
	Store api.Store
	Hooks content.CounterRollbackSink
}

func RegisterRollbackHook(in RollbackHookInputs) error {
	return in.Hooks.AddCounterRollbackHook(contributions.NewRollbackHook(in.Store))
}

type AssetInputs struct {
	Store datastore.Store
	Out   media.SourceSink
}

func RegisterAssets(in AssetInputs) error {
	return in.Out.AddSource(media.Source{
		ID:     "articles",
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

type IndexInspectionInputs struct {
	Store datastore.Store
	Out   maintenance.InspectionSink
}

func RegisterIndexInspections(in IndexInspectionInputs) error {
	return in.Out.AddInspection(store.Inspection(in.Store))
}
