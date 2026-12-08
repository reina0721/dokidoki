// Package moments binds the community moments & lifestyle notes domain leaf.
package moments

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/geoip"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moments/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/moments/internal/http"
)

type Guard = httpapi.Guard
type PurposeUploadSigner = httpapi.PurposeUploadSigner
type AssetMetadataReader = httpapi.AssetMetadataReader
type EmbedLookup = httpapi.EmbedLookup
type ProfileCards = httpapi.ProfileCards
type InteractionPrivacyReader = httpapi.InteractionPrivacyReader
type ContentPolicy = httpapi.ContentPolicy
type TagResolver = httpapi.TagResolver
type DisclosureReader = httpapi.DisclosureReader

type RouteInputs struct {
	Routes        transport.Routes
	Store         api.Store
	Guard         Guard
	Responder     transport.Responder
	PurposeUpload PurposeUploadSigner
	AssetMeta     AssetMetadataReader
	Embeds        EmbedLookup
	Profiles      ProfileCards
	Privacy       InteractionPrivacyReader
	Following     Following
	Mutual        Mutual
	FeedGroups    FeedGroups
	Blocking      BlockRelations
	ContentPolicy ContentPolicy
	Entitlements  entitlement.Evaluator
	Tags          TagResolver
	Disclosures   DisclosureReader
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
		Embeds:        in.Embeds,
		Profiles:      in.Profiles,
		Privacy:       in.Privacy,
		Following:     in.Following,
		Mutual:        in.Mutual,
		FeedGroups:    in.FeedGroups,
		Blocking:      in.Blocking,
		ContentPolicy: in.ContentPolicy,
		Entitlements:  in.Entitlements,
		Tags:          in.Tags,
		Disclosures:   in.Disclosures,
		PeerExtractor: in.PeerExtractor,
		GeoIP:         in.GeoIP,
		Audit:         in.Audit,
		Admission:     in.Admission,
		Clock:         in.Clock,
	}.Register(in.Routes)
}
