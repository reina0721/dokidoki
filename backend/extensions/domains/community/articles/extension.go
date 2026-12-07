// Package articles binds the deep long-form articles, anthologies, revision history,
// diff comparison, and reader errata domain extension leaf.
package articles

import (
	"io"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/geoip"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/contributions"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/richtext"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type Guard = httpapi.Guard
type AccountDirectory = httpapi.AccountDirectory
type ProfileCards = httpapi.ProfileCards
type InteractionPrivacy = httpapi.InteractionPrivacyReader
type Following = httpapi.Following
type Blocking = httpapi.BlockingRelations
type PurposeUpload = httpapi.PurposeUploadSigner
type EmbedLookup = httpapi.EmbedLookup
type AssetReferences = store.AssetReferences

type SetupInputs struct {
	Setups docconn.Preparations
}

func RegisterSetup(in SetupInputs) error {
	return in.Setups.AddSetup(store.Preparation())
}

type StoreInputs struct {
	Database     docconn.Connection
	Transactions transaction.Transactor
	Clock        clock.Source
	Random       io.Reader
	References   AssetReferences
}

func BindStore(in StoreInputs) (result api.Store, err error) {
	return &store.ArticleStore{
		DB:         in.Database,
		Tx:         in.Transactions,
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
	Accounts      AccountDirectory
	Profiles      ProfileCards
	Privacy       InteractionPrivacy
	Following     Following
	Blocking      Blocking
	PurposeUpload PurposeUpload
	EmbedLookup   EmbedLookup
	PeerExtractor geoip.PeerExtractor
	GeoIP         geoip.Lookup
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:         in.Store,
		Richtext:      richtext.New(),
		Guard:         in.Guard,
		Responder:     in.Responder,
		Accounts:      in.Accounts,
		Profiles:      in.Profiles,
		Privacy:       in.Privacy,
		Following:     in.Following,
		Blocking:      in.Blocking,
		PurposeUpload: in.PurposeUpload,
		EmbedLookup:   in.EmbedLookup,
		PeerExtractor: in.PeerExtractor,
		GeoIP:         in.GeoIP,
		Audit:         in.Audit,
		Admission:     in.Admission,
		Clock:         in.Clock,
	}.Register(in.Routes)
}

type SpaceInputs struct {
	Store     api.Store
	Following Following
	Space     content.SpaceSink
	Embeds    content.EmbedSink
}

func RegisterSpace(in SpaceInputs) error {
	if err := in.Space.AddSpaceProvider(contributions.NewSpaceProvider(in.Store, in.Following)); err != nil {
		return err
	}
	return in.Embeds.AddEmbedResolver(contributions.NewEmbedResolver(in.Store, in.Following))
}

type CommentTargetInputs struct {
	Store     api.Store
	Following Following
	Blocking  Blocking
	Targets   content.TargetSink
}

func RegisterCommentTarget(in CommentTargetInputs) error {
	return in.Targets.AddTargetResolver(contributions.NewCommentTargetResolver(in.Store, in.Following, in.Blocking))
}

type AssetInputs struct {
	Database docconn.Connection
	Out      media.SourceSink
}

func RegisterAssets(in AssetInputs) error {
	return in.Out.AddSource(media.Source{
		ID:     "articles",
		Reader: store.AssetReader{Database: in.Database},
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
