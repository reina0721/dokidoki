package httpapi

import (
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/geoip"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moments/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moments/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moments/internal/visibility"
)

const (
	maxTitleRunes           = 120
	maxShortBodyRunes       = 2000
	maxNoteBodyRunes        = 20000
	maxTopics               = 10
	maxTopicRunes           = 40
	maxTagIDs               = 20
	maxRequiredTierIDLen    = 128
	maxDisclosureLabelRunes = 120
	maxMediaItems           = 18
	maxAnchorsPerMedia   = 20
	maxAnchorLabelRunes  = 120
	maxAnchorMetaKeys    = 16
	maxAttachments       = 5
	maxAllowedGroups     = 20
	maxRejectReasonRunes = 500
	defaultImageMaxBytes = 20 << 20
	defaultVideoMaxBytes = 25 << 20
	hardMaxUploadBytes   = 50 << 20
)

// Guard structurally matches sessionguard.decisions@1.0.0.
type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	EvaluateCompliance(context.Context, *access.Principal, string, bool) (access.ComplianceDecision, error)
	CheckCompliance(http.ResponseWriter, *http.Request, *access.Principal, string, bool) (access.ComplianceDecision, bool)
}

// DirectUploadGrant structurally matches assets.purpose-upload@1.0.0.
type DirectUploadGrant = struct {
	AssetKey  string
	UploadURL string
	Method    string
	Headers   map[string]string
	ExpiresAt int64
}

// PurposeUploadSigner structurally matches assets.purpose-upload@1.0.0.
type PurposeUploadSigner interface {
	SignDirectUpload(ctx context.Context, owner, purpose, contentType string, maxBytes int64) (DirectUploadGrant, error)
}

// ImageVariantRecord structurally matches assets.metadata@1.0.0 variant rows.
type ImageVariantRecord = struct {
	Preset string
	Format string
	Width  int
	Height int
	Key    string
	Bytes  int64
}

// AssetMetadata structurally matches assets.metadata@1.0.0 records.
type AssetMetadata = struct {
	AssetKey  string
	Owner     string
	Purpose   string
	Width     int
	Height    int
	BlurHash  string
	Status    string
	Variants  []ImageVariantRecord
	UpdatedAt int64
}

// AssetMetadataReader structurally matches assets.metadata@1.0.0.
type AssetMetadataReader interface {
	BatchMetadata(ctx context.Context, assetKeys []string) (map[string]AssetMetadata, error)
}

// EmbedLookup structurally matches content.embed-lookup@1.0.0.
type EmbedLookup interface {
	BatchResolveEmbeds(ctx context.Context, viewerAccountID string, refs []content.EmbedRef) (map[string]content.EmbedCard, error)
}

// ProfileCard structurally matches profiles.cards@1.0.0.
type ProfileCard = struct {
	AccountID string
	UID       int64
	Username  string
	Nickname  string
	Avatar    string
	Signature string
	Gender    string
}

// ProfileCards structurally matches profiles.cards@1.0.0.
type ProfileCards interface {
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]ProfileCard, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]ProfileCard, error)
}

// InteractionPrivacy structurally matches profiles.interaction-privacy@1.0.0.
type InteractionPrivacy = struct {
	TimelineRange                string
	AllowDirectMessage           string
	AllowMention                 string
	DefaultOriginalImageDownload string
	DefaultWatermarkEnabled      bool
	WatermarkText                string
	DisallowSearchIndexing       bool
	DisallowAICrawling           bool
}

// InteractionPrivacyReader structurally matches profiles.interaction-privacy@1.0.0.
type InteractionPrivacyReader interface {
	InteractionPrivacy(ctx context.Context, accountID string) (InteractionPrivacy, error)
}

// BlockRuleSet structurally matches blocking.content-policy@1.0.0.
type BlockRuleSet = struct {
	Viewer      string
	Authors     []*string
	Tags        []float64
	Keywords    []string
	Expressions []*string
}

// ContentPolicy structurally matches blocking.content-policy@1.0.0.
type ContentPolicy interface {
	ForAccount(context.Context, string) (BlockRuleSet, error)
	TextFilter(context.Context, string) (func(string) bool, error)
}

// WorkDisclosure structurally matches promotions.disclosures@1.0.0.
type WorkDisclosure = struct {
	ContainsCommercialPromotion bool
	DisclosureLabel             string
	BrandDealID                 string
	BrandName                   string
	Locked                      bool
}

// DisclosureReader structurally matches promotions.disclosures@1.0.0.
type DisclosureReader interface {
	BatchWorkDisclosures(ctx context.Context, keys []string) (map[string]WorkDisclosure, error)
}

// ResolvedTagCard structurally matches tags.resolve@1.0.0.
type ResolvedTagCard = struct {
	TagID           int64
	CanonicalTagID  int64
	DefaultLocale   string
	DisplayName     string
	MergedIntoTagID int64
	Locked          bool
}

// TagResolver structurally matches tags.resolve@1.0.0.
type TagResolver interface {
	CanonicalizeIDs(ctx context.Context, ids []int64) ([]int64, error)
	ExpandQueryIDs(ctx context.Context, ids []int64, includeChildren bool) ([]int64, error)
	BatchCardsLocalized(ctx context.Context, ids []int64, locales []string) (map[int64]ResolvedTagCard, error)
}

// Handlers binds all HTTP routes owned by domains.moments.
type Handlers struct {
	Store         api.Store
	Guard         Guard
	Responder     transport.Responder
	PurposeUpload PurposeUploadSigner
	AssetMeta     AssetMetadataReader
	Embeds        EmbedLookup
	Profiles      ProfileCards
	Privacy       InteractionPrivacyReader
	Following     visibility.Following
	Mutual        visibility.Mutual
	FeedGroups    visibility.FeedGroups
	Blocking      visibility.BlockRelations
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

func (h Handlers) checker() visibility.Checker {
	return visibility.Checker{
		Following:    h.Following,
		Mutual:       h.Mutual,
		FeedGroups:   h.FeedGroups,
		Blocking:     h.Blocking,
		Entitlements: h.Entitlements,
	}
}

func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodPost, Path: "/api/v1/moments/media-upload-sessions", Handle: h.Guard.RequireActiveSession(h.createMediaUploadSession)},
		{Method: http.MethodPost, Path: "/api/v1/moments", Handle: h.Guard.RequireActiveSession(h.createMoment)},
		{Method: http.MethodGet, Path: "/api/v1/moments", Handle: h.Guard.Optional(h.listMoments)},
		{Method: http.MethodGet, Path: "/api/v1/moments/{momentId}", Handle: h.Guard.Optional(h.getMoment)},
		{Method: http.MethodPatch, Path: "/api/v1/moments/{momentId}", Handle: h.Guard.RequireActiveSession(h.updateMoment)},
		{Method: http.MethodDelete, Path: "/api/v1/moments/{momentId}", Handle: h.Guard.RequireSession(h.deleteMoment)},
		{Method: http.MethodPut, Path: "/api/v1/moments/{momentId}/like", Handle: h.Guard.RequireActiveSession(h.likeMoment)},
		{Method: http.MethodDelete, Path: "/api/v1/moments/{momentId}/like", Handle: h.Guard.RequireSession(h.unlikeMoment)},
		{Method: http.MethodPost, Path: "/api/v1/moments/{momentId}/repost", Handle: h.Guard.RequireActiveSession(h.repostMoment)},
		{Method: http.MethodGet, Path: "/api/v1/admin/moments/pending", Permission: "admin.moments.moderate", Handle: h.Guard.RequirePermission("admin.moments.moderate", h.adminListPending)},
		{Method: http.MethodPost, Path: "/api/v1/admin/moments/{momentId}/approve", Permission: "admin.moments.moderate", Handle: h.Guard.RequirePermission("admin.moments.moderate", h.adminApprove)},
		{Method: http.MethodPost, Path: "/api/v1/admin/moments/{momentId}/reject", Permission: "admin.moments.moderate", Handle: h.Guard.RequirePermission("admin.moments.moderate", h.adminReject)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/moments/{momentId}", Permission: "admin.moments.moderate", Handle: h.Guard.RequirePermission("admin.moments.moderate", h.adminDelete)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "moments"
		rt.OperationName = rt.ID
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string, details ...transport.FieldError) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil, details...)
}

func (h Handlers) writeRateLimited(w http.ResponseWriter, r *http.Request, retryAfter int) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "moments.rate_limited", nil)
}

func (h Handlers) resolveIPRegion(r *http.Request) *api.IPRegion {
	if h.PeerExtractor == nil || h.GeoIP == nil {
		return nil
	}
	addr, ok := h.PeerExtractor.ClientIP(r)
	if !ok || !addr.IsValid() {
		return nil
	}
	loc, found, err := h.GeoIP.LookupIP(r.Context(), addr, transport.AcceptedLocales(r.Context()))
	if err != nil || !found {
		return nil
	}
	region := strings.TrimSpace(loc.DisplayRegion())
	cc := strings.TrimSpace(loc.CountryCode)
	if cc == "" && region == "" {
		return nil
	}
	return &api.IPRegion{CountryCode: cc, RegionName: region}
}

func validImageContentType(ct string) bool {
	switch strings.ToLower(strings.TrimSpace(ct)) {
	case "image/jpeg", "image/jpg", "image/png", "image/webp", "image/gif", "image/avif", "image/heic", "image/heif":
		return true
	default:
		return false
	}
}

func validMotionContentType(ct string) bool {
	switch strings.ToLower(strings.TrimSpace(ct)) {
	case "video/mp4", "video/quicktime", "video/webm":
		return true
	default:
		return false
	}
}

func (h Handlers) createMediaUploadSession(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.PurposeUpload == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.upload_unavailable")
		return
	}
	var in CreateMediaUploadSessionRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !h.Responder.Decode(w, r, &in) {
			return
		}
	} else if r.Body != nil {
		_, _ = io.Copy(io.Discard, r.Body) // Draining empty body before signing keeps HTTP/1.1 connection reusable.
	}
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	if kind == "" {
		kind = api.MediaKindImage
	}
	if kind != api.MediaKindImage && kind != api.MediaKindLivePhoto {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_media")
		return
	}
	imgCT := strings.TrimSpace(in.ImageContentType)
	if imgCT == "" {
		imgCT = strings.TrimSpace(in.ContentType)
	}
	if imgCT == "" {
		imgCT = "image/jpeg"
	}
	if !validImageContentType(imgCT) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_media")
		return
	}
	imgMax := in.ImageMaxBytes
	if imgMax == 0 {
		imgMax = defaultImageMaxBytes
	}
	if imgMax < 0 || imgMax > hardMaxUploadBytes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_media")
		return
	}
	var motionCT string
	var motionMax int64
	if kind == api.MediaKindLivePhoto {
		motionCT = strings.TrimSpace(in.MotionContentType)
		if motionCT == "" {
			motionCT = "video/mp4"
		}
		if !validMotionContentType(motionCT) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_media")
			return
		}
		motionMax = in.MotionMaxBytes
		if motionMax == 0 {
			motionMax = defaultVideoMaxBytes
		}
		if motionMax < 0 || motionMax > hardMaxUploadBytes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_media")
			return
		}
	}

	release, originOK, allowed, retryAfter := admission.BeginSigningWithRetry(r.Context(), h.Admission, admission.VerifiedUUID(p.AccountID))
	if !originOK {
		h.writeErr(w, r, http.StatusForbidden, "moments.origin_denied")
		return
	}
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	imgGrant, err := h.PurposeUpload.SignDirectUpload(r.Context(), p.AccountID, "moment-image", imgCT, imgMax)
	if err != nil || imgGrant.AssetKey == "" || imgGrant.UploadURL == "" {
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.upload_unavailable")
		return
	}
	out := MediaUploadSessionData{
		Kind: kind,
		Image: UploadGrantDTO{
			AssetKey:  imgGrant.AssetKey,
			UploadURL: imgGrant.UploadURL,
			Method:    imgGrant.Method,
			Headers:   imgGrant.Headers,
			ExpiresAt: formatMillis(imgGrant.ExpiresAt),
		},
	}
	if kind == api.MediaKindLivePhoto {
		motionGrant, mErr := h.PurposeUpload.SignDirectUpload(r.Context(), p.AccountID, "moment-live-video", motionCT, motionMax)
		if mErr != nil || motionGrant.AssetKey == "" || motionGrant.UploadURL == "" {
			h.writeErr(w, r, http.StatusServiceUnavailable, "moments.upload_unavailable")
			return
		}
		out.MotionVideo = &UploadGrantDTO{
			AssetKey:  motionGrant.AssetKey,
			UploadURL: motionGrant.UploadURL,
			Method:    motionGrant.Method,
			Headers:   motionGrant.Headers,
			ExpiresAt: formatMillis(motionGrant.ExpiresAt),
		}
	}
	h.Responder.Created(w, r, out)
}

func normalizeTopics(raw []string) ([]string, bool) {
	if len(raw) > maxTopics {
		return nil, false
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, t := range raw {
		t = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(t), "#"))
		if t == "" || utf8.RuneCountInString(t) > maxTopicRunes {
			return nil, false
		}
		if _, dup := seen[t]; dup {
			continue
		}
		seen[t] = struct{}{}
		out = append(out, t)
	}
	return out, true
}

func validateMediaList(raw []MediaItemInput) ([]api.MediaItem, string) {
	if len(raw) > maxMediaItems {
		return nil, "moments.invalid_media"
	}
	out := make([]api.MediaItem, 0, len(raw))
	for _, m := range raw {
		kind := strings.ToLower(strings.TrimSpace(m.Kind))
		if kind == "" {
			kind = api.MediaKindImage
		}
		if kind != api.MediaKindImage && kind != api.MediaKindLivePhoto {
			return nil, "moments.invalid_media"
		}
		imgKey := strings.TrimSpace(m.ImageKey)
		motionKey := strings.TrimSpace(m.MotionVideoKey)
		if imgKey == "" {
			return nil, "moments.invalid_media"
		}
		if kind == api.MediaKindLivePhoto && motionKey == "" {
			return nil, "moments.invalid_media"
		}
		if kind == api.MediaKindImage && motionKey != "" {
			return nil, "moments.invalid_media"
		}
		if m.Width < 0 || m.Height < 0 || math.IsNaN(m.AspectRatio) || math.IsInf(m.AspectRatio, 0) || m.AspectRatio < 0 {
			return nil, "moments.invalid_media"
		}
		if len(m.Anchors) > maxAnchorsPerMedia {
			return nil, "moments.invalid_anchor"
		}
		anchors := make([]api.MediaAnchor, 0, len(m.Anchors))
		for _, a := range m.Anchors {
			if math.IsNaN(a.X) || math.IsInf(a.X, 0) || a.X < 0 || a.X > 1 ||
				math.IsNaN(a.Y) || math.IsInf(a.Y, 0) || a.Y < 0 || a.Y > 1 {
				return nil, "moments.invalid_anchor"
			}
			ak := strings.ToLower(strings.TrimSpace(a.Kind))
			label := strings.TrimSpace(a.Label)
			refID := strings.TrimSpace(a.RefID)
			if utf8.RuneCountInString(label) > maxAnchorLabelRunes || len(refID) > 128 || len(a.Metadata) > maxAnchorMetaKeys {
				return nil, "moments.invalid_anchor"
			}
			switch ak {
			case api.AnchorKindUser:
				if a.TargetUID <= 0 {
					return nil, "moments.invalid_anchor"
				}
			case api.AnchorKindItem, api.AnchorKindLocation, api.AnchorKindText:
				if label == "" && refID == "" {
					return nil, "moments.invalid_anchor"
				}
			default:
				return nil, "moments.invalid_anchor"
			}
			anchors = append(anchors, api.MediaAnchor{
				AnchorID:  strings.TrimSpace(a.AnchorID),
				X:         a.X,
				Y:         a.Y,
				Kind:      ak,
				TargetUID: a.TargetUID,
				Label:     label,
				RefID:     refID,
				Metadata:  a.Metadata,
			})
		}
		out = append(out, api.MediaItem{
			MediaID:        strings.TrimSpace(m.MediaID),
			Kind:           kind,
			ImageKey:       imgKey,
			MotionVideoKey: motionKey,
			Width:          m.Width,
			Height:         m.Height,
			AspectRatio:    m.AspectRatio,
			BlurHash:       strings.TrimSpace(m.BlurHash),
			Anchors:        anchors,
		})
	}
	return out, ""
}

func validateAttachments(raw []AttachmentInput) ([]api.Attachment, bool) {
	if len(raw) > maxAttachments {
		return nil, false
	}
	out := make([]api.Attachment, 0, len(raw))
	for _, a := range raw {
		kind := strings.ToLower(strings.TrimSpace(a.Kind))
		refID := strings.TrimSpace(a.RefID)
		switch kind {
		case api.AttachKindVideo, api.AttachKindArticle, api.AttachKindMoment, api.AttachKindCollection:
			if refID == "" || len(refID) > 128 {
				return nil, false
			}
			out = append(out, api.Attachment{Kind: kind, RefID: refID})
		case api.AttachKindPOI:
			if a.POI == nil {
				return nil, false
			}
			name := strings.TrimSpace(a.POI.Name)
			addr := strings.TrimSpace(a.POI.Address)
			if name == "" || utf8.RuneCountInString(name) > 120 || utf8.RuneCountInString(addr) > 200 ||
				math.IsNaN(a.POI.Lat) || math.IsInf(a.POI.Lat, 0) || a.POI.Lat < -90 || a.POI.Lat > 90 ||
				math.IsNaN(a.POI.Lng) || math.IsInf(a.POI.Lng, 0) || a.POI.Lng < -180 || a.POI.Lng > 180 {
				return nil, false
			}
			out = append(out, api.Attachment{
				Kind: kind,
				POI:  &api.POI{Name: name, Address: addr, Lat: a.POI.Lat, Lng: a.POI.Lng},
			})
		default:
			return nil, false
		}
	}
	return out, true
}

func normalizeTagIDs(ctx context.Context, raw []int64, resolver TagResolver) ([]int64, bool) {
	if len(raw) > maxTagIDs {
		return nil, false
	}
	if len(raw) == 0 {
		return []int64{}, true
	}
	seen := make(map[int64]struct{}, len(raw))
	clean := make([]int64, 0, len(raw))
	for _, id := range raw {
		if id <= 0 {
			return nil, false
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		clean = append(clean, id)
	}
	if resolver != nil && len(clean) > 0 {
		if canon, err := resolver.CanonicalizeIDs(ctx, clean); err == nil {
			dedup := make([]int64, 0, len(canon))
			seenCanon := make(map[int64]struct{}, len(canon))
			for _, id := range canon {
				if id <= 0 {
					continue
				}
				if _, dup := seenCanon[id]; dup {
					continue
				}
				seenCanon[id] = struct{}{}
				dedup = append(dedup, id)
			}
			return dedup, true
		}
	}
	return clean, true
}

func validateVisibility(vis string, groupIDs []string) (string, []string, bool) {
	v := strings.ToLower(strings.TrimSpace(vis))
	if v == "" {
		v = api.VisibilityPublic
	}
	switch v {
	case api.VisibilityPublic, api.VisibilityFollowersOnly, api.VisibilityMutualOnly, api.VisibilityPrivate,
		api.VisibilitySponsorsOnly, api.VisibilityVIPOnly, api.VisibilityPaid:
		return v, nil, true
	case api.VisibilityGroupsOnly:
		if len(groupIDs) == 0 || len(groupIDs) > maxAllowedGroups {
			return "", nil, false
		}
		seen := make(map[string]struct{}, len(groupIDs))
		cleaned := make([]string, 0, len(groupIDs))
		for _, g := range groupIDs {
			g = strings.TrimSpace(g)
			if g == "" || len(g) > 128 {
				return "", nil, false
			}
			if _, dup := seen[g]; dup {
				continue
			}
			seen[g] = struct{}{}
			cleaned = append(cleaned, g)
		}
		if len(cleaned) == 0 {
			return "", nil, false
		}
		return v, cleaned, true
	default:
		return "", nil, false
	}
}

func validateCommentPolicy(in *CommentPolicyInput) (api.CommentPolicy, bool) {
	if in == nil {
		return api.CommentPolicy{Mode: api.CommentPolicyOpen}, true
	}
	mode := strings.ToLower(strings.TrimSpace(in.Mode))
	if mode == "" {
		mode = api.CommentPolicyOpen
	}
	switch mode {
	case api.CommentPolicyOpen, api.CommentPolicyFollowersOnly, api.CommentPolicyPreModeration, api.CommentPolicyClosed:
		return api.CommentPolicy{Mode: mode}, true
	case api.CommentPolicyFollowersMinDays:
		if in.MinFollowDays < 1 || in.MinFollowDays > 3650 {
			return api.CommentPolicy{}, false
		}
		return api.CommentPolicy{Mode: mode, MinFollowDays: in.MinFollowDays}, true
	default:
		return api.CommentPolicy{}, false
	}
}

func validateAgeRating(raw string) (string, bool) {
	r := strings.ToLower(strings.TrimSpace(raw))
	if r == "" {
		return access.RatingAll, true
	}
	switch r {
	case access.RatingAll, access.RatingTeen, access.RatingMature, access.RatingAdult:
		return r, true
	default:
		return "", false
	}
}

func (h Handlers) enforceAnchorMentionPrivacy(ctx context.Context, actorAccountID string, media []api.MediaItem) (allowed bool, err error) {
	uids := collectAnchorUserUIDs(media)
	if len(uids) == 0 || h.Profiles == nil {
		return true, nil
	}
	cards, err := h.Profiles.BatchByUIDs(ctx, uids)
	if err != nil {
		return false, err
	}
	chk := h.checker()
	for _, uid := range uids {
		card, ok := cards[uid]
		if !ok || card.AccountID == "" || card.AccountID == actorAccountID {
			continue
		}
		var allowMention string
		if h.Privacy != nil {
			priv, pErr := h.Privacy.InteractionPrivacy(ctx, card.AccountID)
			if pErr != nil {
				return false, pErr
			}
			allowMention = priv.AllowMention
		}
		okMention, mErr := chk.CanMention(ctx, actorAccountID, card.AccountID, card.UID, allowMention)
		if mErr != nil {
			return false, mErr
		}
		if !okMention {
			return false, nil
		}
	}
	return true, nil
}

func collectAnchorUserUIDs(media []api.MediaItem) []int64 {
	var uids []int64
	seen := make(map[int64]struct{})
	for _, m := range media {
		for _, a := range m.Anchors {
			if a.Kind == api.AnchorKindUser && a.TargetUID > 0 {
				if _, dup := seen[a.TargetUID]; !dup {
					seen[a.TargetUID] = struct{}{}
					uids = append(uids, a.TargetUID)
				}
			}
		}
	}
	return uids
}

func (h Handlers) createMoment(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	var in CreateMomentRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	h.executeCreate(w, r, p, in)
}

func (h Handlers) repostMoment(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	targetID := strings.TrimSpace(r.PathValue("momentId"))
	if targetID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_id")
		return
	}
	var in RepostMomentRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !h.Responder.Decode(w, r, &in) {
			return
		}
	} else if r.Body != nil {
		_, _ = io.Copy(io.Discard, r.Body) // Draining empty body on fast repost keeps HTTP/1.1 connection reusable.
	}
	mode := strings.ToLower(strings.TrimSpace(in.Mode))
	if mode == "" {
		if strings.TrimSpace(in.Body) != "" || len(in.Media) > 0 || len(in.Attachments) > 0 {
			mode = api.RepostModeQuote
		} else {
			mode = api.RepostModeFast
		}
	}
	h.executeCreate(w, r, p, CreateMomentRequest{
		Kind:                        api.KindShort,
		Body:                        in.Body,
		Topics:                      in.Topics,
		TagIDs:                      in.TagIDs,
		Media:                       in.Media,
		Attachments:                 in.Attachments,
		Repost:                      &RepostInput{Mode: mode, ParentMomentID: targetID},
		Visibility:                  in.Visibility,
		AllowedGroupIDs:             in.AllowedGroupIDs,
		RequiredTierID:              in.RequiredTierID,
		IsTrialPreview:              in.IsTrialPreview,
		ContainsCommercialPromotion: in.ContainsCommercialPromotion,
		DisclosureLabel:             in.DisclosureLabel,
		AgeRating:                   in.AgeRating,
		CommentPolicy:               in.CommentPolicy,
	})
}

func (h Handlers) executeCreate(w http.ResponseWriter, r *http.Request, p access.Principal, in CreateMomentRequest) {
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	if kind == "" {
		kind = api.KindShort
	}
	if kind != api.KindShort && kind != api.KindNote {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_kind")
		return
	}
	title := strings.TrimSpace(in.Title)
	body := strings.TrimSpace(in.Body)
	if utf8.RuneCountInString(title) > maxTitleRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_input")
		return
	}
	if kind == api.KindNote {
		if title == "" || utf8.RuneCountInString(body) > maxNoteBodyRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_input")
			return
		}
	} else {
		if utf8.RuneCountInString(body) > maxShortBodyRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_input")
			return
		}
	}

	topics, ok := normalizeTopics(in.Topics)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_input")
		return
	}
	tagIDs, ok := normalizeTagIDs(r.Context(), in.TagIDs, h.Tags)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_input")
		return
	}
	requiredTierID := strings.TrimSpace(in.RequiredTierID)
	disclosureLabel := strings.TrimSpace(in.DisclosureLabel)
	if len(requiredTierID) > maxRequiredTierIDLen || utf8.RuneCountInString(disclosureLabel) > maxDisclosureLabelRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_input")
		return
	}
	media, mediaErrCode := validateMediaList(in.Media)
	if mediaErrCode != "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, mediaErrCode)
		return
	}
	attachments, ok := validateAttachments(in.Attachments)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_attachment")
		return
	}
	var repost *api.RepostInfo
	if in.Repost != nil {
		mode := strings.ToLower(strings.TrimSpace(in.Repost.Mode))
		parentID := strings.TrimSpace(in.Repost.ParentMomentID)
		if (mode != api.RepostModeFast && mode != api.RepostModeQuote) || parentID == "" {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_repost")
			return
		}
		if mode == api.RepostModeQuote && body == "" && len(media) == 0 && len(attachments) == 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_repost")
			return
		}
		repost = &api.RepostInfo{Mode: mode, ParentMomentID: parentID}
	}
	if repost == nil && body == "" && len(media) == 0 && len(attachments) == 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_input")
		return
	}

	vis, allowedGroups, ok := validateVisibility(in.Visibility, in.AllowedGroupIDs)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_visibility")
		return
	}
	commentPolicy, ok := validateCommentPolicy(in.CommentPolicy)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_comment_policy")
		return
	}
	ageRating, ok := validateAgeRating(in.AgeRating)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_input")
		return
	}
	status := strings.ToLower(strings.TrimSpace(in.Status))
	if status == "" {
		status = api.StatusPublished
	}
	if status != api.StatusPublished && status != api.StatusPending {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_input")
		return
	}

	mentionOK, err := h.enforceAnchorMentionPrivacy(r.Context(), p.AccountID, media)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
		return
	}
	if !mentionOK {
		h.writeErr(w, r, http.StatusForbidden, "moments.anchor_mention_forbidden")
		return
	}

	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
		return
	}
	saved, err := h.Store.Create(r.Context(), api.CreateInput{
		AuthorAccountID:             p.AccountID,
		AuthorUID:                   p.UID,
		Kind:                        kind,
		Title:                       title,
		Body:                        body,
		Topics:                      topics,
		TagIDs:                      tagIDs,
		Media:                       media,
		Attachments:                 attachments,
		Repost:                      repost,
		Visibility:                  vis,
		AllowedGroupIDs:             allowedGroups,
		RequiredTierID:              requiredTierID,
		IsTrialPreview:              in.IsTrialPreview,
		ContainsCommercialPromotion: in.ContainsCommercialPromotion,
		DisclosureLabel:             disclosureLabel,
		Status:                      status,
		AgeRating:                   ageRating,
		CommentPolicy:               commentPolicy,
		IPRegion:                    h.resolveIPRegion(r),
		Now:                         clock.Now(h.Clock).UnixMilli(),
	})
	switch {
	case err == nil:
		items := h.hydrateMoments(r.Context(), p.AccountID, []api.Moment{saved})
		h.Responder.Created(w, r, items[0])
	case errors.Is(err, api.ErrRepostTargetUnavailable):
		h.writeErr(w, r, http.StatusNotFound, "moments.repost_target_unavailable")
	case errors.Is(err, api.ErrRepostForbidden):
		h.writeErr(w, r, http.StatusForbidden, "moments.repost_forbidden")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
	}
}

func (h Handlers) getMoment(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var sub admission.Subject
	var viewerID string
	if viewer != nil {
		sub = admission.VerifiedUUID(viewer.AccountID)
		viewerID = viewer.AccountID
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Lookup, sub)
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	momentID := strings.TrimSpace(r.PathValue("momentId"))
	if momentID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_id")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
		return
	}
	m, found, err := h.Store.GetByID(r.Context(), momentID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "moments.not_found")
		return
	}

	canView, reason, err := h.checker().CanView(r.Context(), viewerID, m, true)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
		return
	}
	if !canView {
		switch reason {
		case "blocked":
			h.writeErr(w, r, http.StatusForbidden, "moments.user_blocked")
		case "private", "followers_only", "mutual_only", "groups_only":
			h.writeErr(w, r, http.StatusForbidden, "moments.visibility_restricted")
		case "sponsors_only", "vip_only", "paid":
			h.writeErr(w, r, http.StatusForbidden, "moments.entitlement_required")
		default:
			h.writeErr(w, r, http.StatusNotFound, "moments.not_found")
		}
		return
	}

	isAuthor := viewerID != "" && viewerID == m.AuthorAccountID
	if !isAuthor && h.Guard != nil {
		if _, ok := h.Guard.CheckCompliance(w, r, viewer, m.AgeRating, m.YouthPoolApproved); !ok {
			return
		}
	}

	disallowSearch := m.Visibility != api.VisibilityPublic
	disallowAI := false
	if h.Privacy != nil {
		if priv, pErr := h.Privacy.InteractionPrivacy(r.Context(), m.AuthorAccountID); pErr == nil {
			disallowSearch = disallowSearch || priv.DisallowSearchIndexing
			disallowAI = priv.DisallowAICrawling
		}
	}
	transport.ApplyIndexingHeaders(w.Header(), disallowSearch, disallowAI)

	items := h.hydrateMoments(r.Context(), viewerID, []api.Moment{m})
	h.Responder.OK(w, r, items[0])
}

func (h Handlers) resolveContentBlockPolicy(ctx context.Context, viewerID string) ([]string, []int64, map[int64]struct{}, func(string) bool) {
	if h.ContentPolicy == nil || viewerID == "" {
		return nil, nil, nil, nil
	}
	rules, err := h.ContentPolicy.ForAccount(ctx, viewerID)
	if err != nil {
		return nil, nil, nil, nil
	}
	var excluded []string
	for _, a := range rules.Authors {
		if a != nil && *a != "" {
			excluded = append(excluded, *a)
		}
	}
	var excludedTags []int64
	var blockedTagSet map[int64]struct{}
	if len(rules.Tags) > 0 {
		rawTags := make([]int64, 0, len(rules.Tags))
		seen := make(map[int64]struct{}, len(rules.Tags))
		for _, t := range rules.Tags {
			if !math.IsNaN(t) && !math.IsInf(t, 0) && t > 0 && t == math.Trunc(t) {
				tid := int64(t)
				if _, dup := seen[tid]; !dup {
					seen[tid] = struct{}{}
					rawTags = append(rawTags, tid)
				}
			}
		}
		if len(rawTags) > 0 {
			if h.Tags != nil {
				if expanded, expErr := h.Tags.ExpandQueryIDs(ctx, rawTags, false); expErr == nil && len(expanded) > 0 {
					rawTags = expanded
				}
			}
			excludedTags = rawTags
			blockedTagSet = make(map[int64]struct{}, len(rawTags))
			for _, tid := range rawTags {
				blockedTagSet[tid] = struct{}{}
			}
		}
	}
	textMatch, _ := h.ContentPolicy.TextFilter(ctx, viewerID)
	return excluded, excludedTags, blockedTagSet, textMatch
}

func hasBlockedTag(tagIDs []int64, blocked map[int64]struct{}) bool {
	if len(blocked) == 0 || len(tagIDs) == 0 {
		return false
	}
	for _, id := range tagIDs {
		if _, hit := blocked[id]; hit {
			return true
		}
	}
	return false
}

func (h Handlers) listMoments(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var sub admission.Subject
	var viewerID string
	if viewer != nil {
		sub = admission.VerifiedUUID(viewer.AccountID)
		viewerID = viewer.AccountID
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Lookup, sub)
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	q := r.URL.Query()
	topic := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(q.Get("topic")), "#"))
	kind := strings.ToLower(strings.TrimSpace(q.Get("kind")))
	if kind != "" && kind != api.KindShort && kind != api.KindNote {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_kind")
		return
	}
	cp, errs := transport.ParseCursorPage(q, 20, 100)
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_pagination", errs...)
		return
	}
	var (
		cur       momentCursor
		hasCursor bool
	)
	if cp.Cursor != "" {
		if err := transport.DecodeCursor(cp.Cursor, &cur); err != nil || cur.T < 0 || strings.TrimSpace(cur.ID) == "" {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_cursor")
			return
		}
		cur.ID = strings.TrimSpace(cur.ID)
		hasCursor = true
	}

	var youthOnly bool
	if h.Guard != nil {
		decision, cErr := h.Guard.EvaluateCompliance(r.Context(), viewer, access.RatingAll, true)
		if cErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
			return
		}
		if !decision.Allowed {
			h.writeErr(w, r, http.StatusForbidden, "moments.youth_restricted")
			return
		}
		youthOnly = decision.YouthOnly
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
		return
	}

	excludedAuthors, excludedTagIDs, blockedTagSet, textMatch := h.resolveContentBlockPolicy(r.Context(), viewerID)
	chk := h.checker()

	filterBatch := func(raw []api.Moment) ([]api.Moment, bool, api.Moment) {
		kept := make([]api.Moment, 0, len(raw))
		var last api.Moment
		hasLast := false
		for _, m := range raw {
			last = m
			hasLast = true
			if hasBlockedTag(m.TagIDs, blockedTagSet) {
				continue
			}
			if textMatch != nil && (textMatch(m.Title) || textMatch(m.Body)) {
				continue
			}
			if viewerID != "" && m.AuthorAccountID != viewerID {
				blocked, bErr := chk.IsBlockedBetween(r.Context(), viewerID, m.AuthorAccountID, m.AuthorUID)
				if bErr == nil && blocked {
					continue
				}
			}
			kept = append(kept, m)
		}
		return kept, hasLast, last
	}

	raw, hasMore, err := h.Store.ListPublic(r.Context(), api.PublicListQuery{
		Topic:           topic,
		Kind:            kind,
		YouthOnly:       youthOnly,
		ExcludedAuthors: excludedAuthors,
		ExcludedTagIDs:  excludedTagIDs,
		BeforeTime:      cur.T,
		BeforeID:        cur.ID,
		HasCursor:       hasCursor,
		Limit:           cp.Limit,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
		return
	}
	kept, hasLast, lastScanned := filterBatch(raw)
	// Backfill at most 1 extra batch when post-query text or bidirectional block filtering trims the page.
	if len(kept) < cp.Limit && hasMore && hasLast {
		extra, extraMore, extraErr := h.Store.ListPublic(r.Context(), api.PublicListQuery{
			Topic:           topic,
			Kind:            kind,
			YouthOnly:       youthOnly,
			ExcludedAuthors: excludedAuthors,
			ExcludedTagIDs:  excludedTagIDs,
			BeforeTime:      lastScanned.CreatedAt,
			BeforeID:        lastScanned.MomentID,
			HasCursor:       true,
			Limit:           cp.Limit,
		})
		if extraErr == nil {
			hasMore = extraMore
			for _, m := range extra {
				lastScanned = m
				hasLast = true
				if hasBlockedTag(m.TagIDs, blockedTagSet) {
					continue
				}
				if textMatch != nil && (textMatch(m.Title) || textMatch(m.Body)) {
					continue
				}
				if viewerID != "" && m.AuthorAccountID != viewerID {
					blocked, bErr := chk.IsBlockedBetween(r.Context(), viewerID, m.AuthorAccountID, m.AuthorUID)
					if bErr == nil && blocked {
						continue
					}
				}
				kept = append(kept, m)
				if len(kept) >= cp.Limit {
					hasMore = true
					break
				}
			}
		}
	}

	if h.Privacy != nil && len(kept) > 0 {
		seenAuthors := make(map[string]struct{}, len(kept))
		var noSearch, noAI bool
		for _, m := range kept {
			if _, ok := seenAuthors[m.AuthorAccountID]; ok {
				continue
			}
			seenAuthors[m.AuthorAccountID] = struct{}{}
			if priv, pErr := h.Privacy.InteractionPrivacy(r.Context(), m.AuthorAccountID); pErr == nil {
				noSearch = noSearch || priv.DisallowSearchIndexing
				noAI = noAI || priv.DisallowAICrawling
			}
		}
		transport.ApplyIndexingHeaders(w.Header(), noSearch, noAI)
	}

	var nextCursor string
	if hasMore && hasLast {
		if tok, encErr := transport.EncodeCursor(momentCursor{T: lastScanned.CreatedAt, ID: lastScanned.MomentID}); encErr == nil {
			nextCursor = tok
		}
	}
	h.Responder.OK(w, r, h.hydrateMoments(r.Context(), viewerID, kept), &transport.Meta{
		Page: &transport.PageMeta{
			PageSize:   cp.Limit,
			HasMore:    hasMore,
			NextCursor: nextCursor,
		},
	})
}

func (h Handlers) updateMoment(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	momentID := strings.TrimSpace(r.PathValue("momentId"))
	if momentID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_id")
		return
	}
	var in UpdateMomentRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
		return
	}
	existing, found, err := h.Store.GetByID(r.Context(), momentID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "moments.not_found")
		return
	}
	if existing.AuthorAccountID != p.AccountID {
		h.writeErr(w, r, http.StatusForbidden, "moments.forbidden")
		return
	}

	upd := api.UpdateInput{
		MomentID:       momentID,
		ActorAccountID: p.AccountID,
		Now:            clock.Now(h.Clock).UnixMilli(),
	}
	if in.Title.Set {
		if in.Title.Null {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_input")
			return
		}
		t := strings.TrimSpace(in.Title.Value)
		if utf8.RuneCountInString(t) > maxTitleRunes || (existing.Kind == api.KindNote && t == "") {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_input")
			return
		}
		upd.Title = &t
	}
	if in.Body.Set {
		if in.Body.Null {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_input")
			return
		}
		b := strings.TrimSpace(in.Body.Value)
		maxB := maxShortBodyRunes
		if existing.Kind == api.KindNote {
			maxB = maxNoteBodyRunes
		}
		if utf8.RuneCountInString(b) > maxB {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_input")
			return
		}
		upd.Body = &b
	}
	if in.Topics.Set {
		if in.Topics.Null {
			empty := []string{}
			upd.Topics = &empty
		} else {
			topics, ok := normalizeTopics(in.Topics.Value)
			if !ok {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_input")
				return
			}
			upd.Topics = &topics
		}
	}
	if in.TagIDs.Set {
		if in.TagIDs.Null {
			empty := []int64{}
			upd.TagIDs = &empty
		} else {
			tagIDs, ok := normalizeTagIDs(r.Context(), in.TagIDs.Value, h.Tags)
			if !ok {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_input")
				return
			}
			upd.TagIDs = &tagIDs
		}
	}
	if in.Media.Set {
		if in.Media.Null {
			empty := []api.MediaItem{}
			upd.Media = &empty
		} else {
			media, mediaErrCode := validateMediaList(in.Media.Value)
			if mediaErrCode != "" {
				h.writeErr(w, r, http.StatusUnprocessableEntity, mediaErrCode)
				return
			}
			mentionOK, mErr := h.enforceAnchorMentionPrivacy(r.Context(), p.AccountID, media)
			if mErr != nil {
				h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
				return
			}
			if !mentionOK {
				h.writeErr(w, r, http.StatusForbidden, "moments.anchor_mention_forbidden")
				return
			}
			upd.Media = &media
		}
	}
	if in.Attachments.Set {
		if in.Attachments.Null {
			empty := []api.Attachment{}
			upd.Attachments = &empty
		} else {
			atts, ok := validateAttachments(in.Attachments.Value)
			if !ok {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_attachment")
				return
			}
			upd.Attachments = &atts
		}
	}
	if in.Visibility.Set || in.AllowedGroupIDs.Set {
		effVis := existing.Visibility
		if in.Visibility.Set {
			if in.Visibility.Null {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_visibility")
				return
			}
			effVis = in.Visibility.Value
		}
		effGroups := existing.AllowedGroupIDs
		if in.AllowedGroupIDs.Set {
			if in.AllowedGroupIDs.Null {
				effGroups = nil
			} else {
				effGroups = in.AllowedGroupIDs.Value
			}
		}
		vis, groups, ok := validateVisibility(effVis, effGroups)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_visibility")
			return
		}
		upd.Visibility = &vis
		upd.AllowedGroupIDs = &groups
	}
	if in.RequiredTierID.Set {
		if in.RequiredTierID.Null {
			empty := ""
			upd.RequiredTierID = &empty
		} else {
			tierID := strings.TrimSpace(in.RequiredTierID.Value)
			if len(tierID) > maxRequiredTierIDLen {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_input")
				return
			}
			upd.RequiredTierID = &tierID
		}
	}
	if in.IsTrialPreview.Set {
		if in.IsTrialPreview.Null {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_input")
			return
		}
		v := in.IsTrialPreview.Value
		upd.IsTrialPreview = &v
	}
	if in.ContainsCommercialPromotion.Set {
		if in.ContainsCommercialPromotion.Null {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_input")
			return
		}
		v := in.ContainsCommercialPromotion.Value
		upd.ContainsCommercialPromotion = &v
	}
	if in.DisclosureLabel.Set {
		if in.DisclosureLabel.Null {
			empty := ""
			upd.DisclosureLabel = &empty
		} else {
			label := strings.TrimSpace(in.DisclosureLabel.Value)
			if utf8.RuneCountInString(label) > maxDisclosureLabelRunes {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_input")
				return
			}
			upd.DisclosureLabel = &label
		}
	}
	if in.AgeRating.Set {
		if in.AgeRating.Null {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_input")
			return
		}
		ar, ok := validateAgeRating(in.AgeRating.Value)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_input")
			return
		}
		upd.AgeRating = &ar
	}
	if in.CommentPolicy.Set {
		if in.CommentPolicy.Null || in.CommentPolicy.Value == nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_comment_policy")
			return
		}
		cp, ok := validateCommentPolicy(in.CommentPolicy.Value)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_comment_policy")
			return
		}
		upd.CommentPolicy = &cp
	}

	saved, err := h.Store.Update(r.Context(), upd)
	switch {
	case err == nil:
		items := h.hydrateMoments(r.Context(), p.AccountID, []api.Moment{saved})
		h.Responder.OK(w, r, items[0])
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "moments.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "moments.forbidden")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
	}
}

func (h Handlers) deleteMoment(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	momentID := strings.TrimSpace(r.PathValue("momentId"))
	if momentID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_id")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
		return
	}
	err := h.Store.Delete(r.Context(), momentID, p.AccountID, false, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "moments.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "moments.forbidden")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
	}
}

func (h Handlers) likeMoment(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	momentID := strings.TrimSpace(r.PathValue("momentId"))
	if momentID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_id")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
		return
	}
	res, err := h.Store.SetLike(r.Context(), momentID, p.AccountID, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.OK(w, r, LikeData{Liked: res.Liked, LikeCount: res.LikeCount})
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "moments.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "moments.visibility_restricted")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
	}
}

func (h Handlers) unlikeMoment(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	momentID := strings.TrimSpace(r.PathValue("momentId"))
	if momentID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_id")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
		return
	}
	res, err := h.Store.RemoveLike(r.Context(), momentID, p.AccountID)
	switch {
	case err == nil:
		h.Responder.OK(w, r, LikeData{Liked: res.Liked, LikeCount: res.LikeCount})
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "moments.not_found")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
	}
}

func (h Handlers) adminListPending(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_pagination", errs...)
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
		return
	}
	rows, total, err := h.Store.ListPending(r.Context(), pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
		return
	}
	h.Responder.OK(w, r, h.hydrateMoments(r.Context(), "", rows), &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pg.Page,
			PageSize: pg.PageSize,
			Total:    total,
			HasMore:  int64(pg.Page*pg.PageSize) < total,
		},
	})
}

func (h Handlers) adminApprove(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	momentID := strings.TrimSpace(r.PathValue("momentId"))
	if momentID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_id")
		return
	}
	var in ApproveMomentRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !h.Responder.Decode(w, r, &in) {
			return
		}
	} else if r.Body != nil {
		_, _ = io.Copy(io.Discard, r.Body) // Draining empty approve request body keeps HTTP/1.1 connection reusable.
	}
	if in.AgeRating != nil {
		ar, ok := validateAgeRating(*in.AgeRating)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_input")
			return
		}
		in.AgeRating = &ar
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
		return
	}
	saved, err := h.Store.Approve(r.Context(), api.ApproveInput{
		MomentID:          momentID,
		AgeRating:         in.AgeRating,
		YouthPoolApproved: in.YouthPoolApproved,
		EditorID:          p.AccountID,
		Now:               clock.Now(h.Clock).UnixMilli(),
	})
	event := audit.Event{
		Action:  audit.Define("moments.admin.approve"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("moment", momentID),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; business commit already succeeded.
		items := h.hydrateMoments(r.Context(), "", []api.Moment{saved})
		h.Responder.OK(w, r, items[0])
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; 404 response still proceeds.
		h.writeErr(w, r, http.StatusNotFound, "moments.not_found")
	case errors.Is(err, api.ErrAlreadyPublished):
		event.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; 409 response still proceeds.
		h.writeErr(w, r, http.StatusConflict, "moments.already_published")
	default:
		event.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; 503 response still proceeds.
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
	}
}

func (h Handlers) adminReject(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	momentID := strings.TrimSpace(r.PathValue("momentId"))
	if momentID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_id")
		return
	}
	var in RejectMomentRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !h.Responder.Decode(w, r, &in) {
			return
		}
	} else if r.Body != nil {
		_, _ = io.Copy(io.Discard, r.Body) // Draining empty reject request body keeps HTTP/1.1 connection reusable.
	}
	reason := strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(reason) > maxRejectReasonRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_input")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
		return
	}
	saved, err := h.Store.Reject(r.Context(), api.RejectInput{
		MomentID: momentID,
		Reason:   reason,
		EditorID: p.AccountID,
		Now:      clock.Now(h.Clock).UnixMilli(),
	})
	event := audit.Event{
		Action:  audit.Define("moments.admin.reject"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("moment", momentID),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; business commit already succeeded.
		items := h.hydrateMoments(r.Context(), "", []api.Moment{saved})
		h.Responder.OK(w, r, items[0])
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; 404 response still proceeds.
		h.writeErr(w, r, http.StatusNotFound, "moments.not_found")
	case errors.Is(err, api.ErrAlreadyPublished):
		event.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; 409 response still proceeds.
		h.writeErr(w, r, http.StatusConflict, "moments.already_published")
	default:
		event.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; 503 response still proceeds.
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
	}
}

func (h Handlers) adminDelete(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	momentID := strings.TrimSpace(r.PathValue("momentId"))
	if momentID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moments.invalid_id")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
		return
	}
	err := h.Store.Delete(r.Context(), momentID, p.AccountID, true, clock.Now(h.Clock).UnixMilli())
	event := audit.Event{
		Action:  audit.Define("moments.admin.delete"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("moment", momentID),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; delete commit already succeeded.
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; 404 response still proceeds.
		h.writeErr(w, r, http.StatusNotFound, "moments.not_found")
	default:
		event.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit persistence errors belong to the recorder; 503 response still proceeds.
		h.writeErr(w, r, http.StatusServiceUnavailable, "moments.service_unavailable")
	}
}

// hydrateMoments enriches domain Moment records with author profile cards, anchor user profiles
// (respecting blocking & allowMention privacy), media variants/metadata, polymorphic embed cards
// & POI projections, repost parent/root summaries or structured tombstones, and viewer like flags.
func (h Handlers) hydrateMoments(ctx context.Context, viewerAccountID string, items []api.Moment) []MomentData {
	if len(items) == 0 {
		return []MomentData{}
	}

	momentIDs := make([]string, 0, len(items))
	authorSet := make(map[string]struct{}, len(items))
	var authorIDs []string
	anchorUIDSet := make(map[int64]struct{})
	var anchorUIDs []int64
	assetKeySet := make(map[string]struct{})
	var assetKeys []string
	var embedRefs []content.EmbedRef
	embedSeen := make(map[string]struct{})
	repostIDSet := make(map[string]struct{})
	var repostIDs []string

	for _, m := range items {
		momentIDs = append(momentIDs, m.MomentID)
		if m.AuthorAccountID != "" {
			if _, ok := authorSet[m.AuthorAccountID]; !ok {
				authorSet[m.AuthorAccountID] = struct{}{}
				authorIDs = append(authorIDs, m.AuthorAccountID)
			}
		}
		for _, med := range m.Media {
			if med.ImageKey != "" {
				if _, ok := assetKeySet[med.ImageKey]; !ok {
					assetKeySet[med.ImageKey] = struct{}{}
					assetKeys = append(assetKeys, med.ImageKey)
				}
			}
			for _, a := range med.Anchors {
				if a.Kind == api.AnchorKindUser && a.TargetUID > 0 {
					if _, ok := anchorUIDSet[a.TargetUID]; !ok {
						anchorUIDSet[a.TargetUID] = struct{}{}
						anchorUIDs = append(anchorUIDs, a.TargetUID)
					}
				}
			}
		}
		for _, att := range m.Attachments {
			if att.Kind != api.AttachKindPOI && att.RefID != "" {
				k := strings.ToLower(att.Kind) + ":" + att.RefID
				if _, ok := embedSeen[k]; !ok {
					embedSeen[k] = struct{}{}
					embedRefs = append(embedRefs, content.EmbedRef{Kind: att.Kind, ID: att.RefID})
				}
			}
		}
		if m.Repost != nil {
			for _, rid := range []string{m.Repost.ParentMomentID, m.Repost.RootMomentID} {
				if rid != "" {
					if _, ok := repostIDSet[rid]; !ok {
						repostIDSet[rid] = struct{}{}
						repostIDs = append(repostIDs, rid)
					}
				}
			}
		}
	}

	var repostTargets map[string]api.Moment
	if h.Store != nil && len(repostIDs) > 0 {
		if fetched, err := h.Store.BatchGetByIDs(ctx, repostIDs); err == nil {
			repostTargets = fetched
			for _, rt := range fetched {
				if rt.AuthorAccountID != "" {
					if _, ok := authorSet[rt.AuthorAccountID]; !ok {
						authorSet[rt.AuthorAccountID] = struct{}{}
						authorIDs = append(authorIDs, rt.AuthorAccountID)
					}
				}
			}
		}
	}

	var authorCards map[string]ProfileCard
	if h.Profiles != nil && len(authorIDs) > 0 {
		if cards, err := h.Profiles.BatchByAccountIDs(ctx, authorIDs); err == nil {
			authorCards = cards
		}
	}

	var anchorCards map[int64]ProfileCard
	if h.Profiles != nil && len(anchorUIDs) > 0 {
		if cards, err := h.Profiles.BatchByUIDs(ctx, anchorUIDs); err == nil {
			anchorCards = cards
		}
	}

	var assetMeta map[string]AssetMetadata
	if h.AssetMeta != nil && len(assetKeys) > 0 {
		if meta, err := h.AssetMeta.BatchMetadata(ctx, assetKeys); err == nil {
			assetMeta = meta
		}
	}

	var embedCards map[string]content.EmbedCard
	if h.Embeds != nil && len(embedRefs) > 0 {
		if cards, err := h.Embeds.BatchResolveEmbeds(ctx, viewerAccountID, embedRefs); err == nil {
			embedCards = cards
		}
	}

	var viewerLikes map[string]bool
	if h.Store != nil && viewerAccountID != "" && len(momentIDs) > 0 {
		if likes, err := h.Store.BatchViewerLikes(ctx, viewerAccountID, momentIDs); err == nil {
			viewerLikes = likes
		}
	}

	var disclosures map[string]WorkDisclosure
	if h.Disclosures != nil && len(momentIDs) > 0 {
		discKeys := make([]string, 0, len(momentIDs))
		for _, id := range momentIDs {
			discKeys = append(discKeys, "moment:"+id)
		}
		if fetched, err := h.Disclosures.BatchWorkDisclosures(ctx, discKeys); err == nil {
			disclosures = fetched
		}
	}

	chk := h.checker()
	privacyCache := make(map[string]InteractionPrivacy)
	getPrivacy := func(accountID string) (InteractionPrivacy, bool) {
		if h.Privacy == nil || accountID == "" {
			return InteractionPrivacy{}, false
		}
		if v, ok := privacyCache[accountID]; ok {
			return v, true
		}
		v, err := h.Privacy.InteractionPrivacy(ctx, accountID)
		if err != nil {
			return InteractionPrivacy{}, false
		}
		privacyCache[accountID] = v
		return v, true
	}

	out := make([]MomentData, 0, len(items))
	for _, m := range items {
		tagIDs := slices.Clone(m.TagIDs)
		if tagIDs == nil {
			tagIDs = []int64{}
		}
		dto := MomentData{
			MomentID:          m.MomentID,
			AuthorUID:         m.AuthorUID,
			Kind:              m.Kind,
			Title:             m.Title,
			Body:              m.Body,
			Topics:            m.Topics,
			TagIDs:            tagIDs,
			Media:             make([]MediaItemDTO, 0, len(m.Media)),
			Attachments:       make([]AttachmentDTO, 0, len(m.Attachments)),
			Visibility:        m.Visibility,
			RequiredTierID:    m.RequiredTierID,
			IsTrialPreview:    m.IsTrialPreview,
			Status:            m.Status,
			RejectReason:      m.RejectReason,
			AgeRating:         m.AgeRating,
			YouthPoolApproved: m.YouthPoolApproved,
			CommentPolicy:     CommentPolicyDTO{Mode: m.CommentPolicy.Mode, MinFollowDays: m.CommentPolicy.MinFollowDays},
			RepostCount:       m.RepostCount,
			LikeCount:         m.LikeCount,
			CommentCount:      m.CommentCount,
			ViewerLiked:       viewerLikes[m.MomentID],
			CreatedAt:         formatMillis(m.CreatedAt),
			UpdatedAt:         formatMillis(m.UpdatedAt),
		}
		if cd := resolveCommercialDisclosure(m.ContainsCommercialPromotion, m.DisclosureLabel, disclosures["moment:"+m.MomentID]); cd != nil {
			dto.ContainsCommercialPromotion = cd.ContainsCommercialPromotion
			dto.DisclosureLabel = cd.DisclosureLabel
			dto.CommercialDisclosure = cd
		}
		if dto.Topics == nil {
			dto.Topics = []string{}
		}
		if viewerAccountID != "" && viewerAccountID == m.AuthorAccountID && len(m.AllowedGroupIDs) > 0 {
			dto.AllowedGroupIDs = m.AllowedGroupIDs
		}
		if m.IPRegion != nil && (m.IPRegion.CountryCode != "" || m.IPRegion.RegionName != "") {
			dto.IPRegion = &IPRegionDTO{
				CountryCode: m.IPRegion.CountryCode,
				RegionName:  m.IPRegion.RegionName,
			}
		}
		if prof, ok := authorCards[m.AuthorAccountID]; ok {
			dto.AuthorUsername = prof.Username
			dto.AuthorNickname = prof.Nickname
			dto.AuthorAvatar = prof.Avatar
			if dto.AuthorUID == 0 {
				dto.AuthorUID = prof.UID
			}
		}

		// Hydrate media items + variants + anchors.
		for _, med := range m.Media {
			w, ht, bh, ar := med.Width, med.Height, med.BlurHash, med.AspectRatio
			var variants []MediaVariantDTO
			if am, ok := assetMeta[med.ImageKey]; ok {
				if am.Width > 0 && am.Height > 0 {
					w, ht = am.Width, am.Height
					ar = float64(w) / float64(ht)
				}
				if am.BlurHash != "" {
					bh = am.BlurHash
				}
				if len(am.Variants) > 0 {
					variants = make([]MediaVariantDTO, 0, len(am.Variants))
					for _, v := range am.Variants {
						variants = append(variants, MediaVariantDTO{
							Preset: v.Preset,
							Format: v.Format,
							Width:  v.Width,
							Height: v.Height,
							Key:    v.Key,
							Bytes:  v.Bytes,
						})
					}
				}
			}
			anchorsDTO := make([]MediaAnchorDTO, 0, len(med.Anchors))
			for _, a := range med.Anchors {
				ad := MediaAnchorDTO{
					AnchorID:  a.AnchorID,
					X:         a.X,
					Y:         a.Y,
					Kind:      a.Kind,
					TargetUID: a.TargetUID,
					Label:     a.Label,
					RefID:     a.RefID,
					Metadata:  a.Metadata,
				}
				if a.Kind == api.AnchorKindUser && a.TargetUID > 0 {
					if card, ok := anchorCards[a.TargetUID]; ok {
						blockedViewer, bErr := chk.IsBlockedBetween(ctx, viewerAccountID, card.AccountID, card.UID)
						var allowMention string
						if priv, hasPriv := getPrivacy(card.AccountID); hasPriv {
							allowMention = priv.AllowMention
						}
						mentionAllowed, mErr := chk.CanMention(ctx, m.AuthorAccountID, card.AccountID, card.UID, allowMention)
						if (bErr == nil && blockedViewer) || (mErr == nil && !mentionAllowed) {
							ad.MentionRestricted = true
						} else if bErr == nil && mErr == nil {
							ad.TargetUser = &UserSummaryDTO{
								UID:      card.UID,
								Username: card.Username,
								Nickname: card.Nickname,
								Avatar:   card.Avatar,
							}
						}
					}
				}
				anchorsDTO = append(anchorsDTO, ad)
			}
			dto.Media = append(dto.Media, MediaItemDTO{
				MediaID:        med.MediaID,
				Kind:           med.Kind,
				ImageKey:       med.ImageKey,
				MotionVideoKey: med.MotionVideoKey,
				Width:          w,
				Height:         ht,
				AspectRatio:    ar,
				BlurHash:       bh,
				Variants:       variants,
				Anchors:        anchorsDTO,
			})
		}

		// Hydrate polymorphic attachments + POI cards.
		for _, att := range m.Attachments {
			if att.Kind == api.AttachKindPOI && att.POI != nil {
				dto.Attachments = append(dto.Attachments, AttachmentDTO{
					Kind: api.AttachKindPOI,
					POI: &POIDTO{
						Name:    att.POI.Name,
						Address: att.POI.Address,
						Lat:     att.POI.Lat,
						Lng:     att.POI.Lng,
					},
					Card: &EmbedCardDTO{
						Kind:      api.AttachKindPOI,
						Title:     att.POI.Name,
						Summary:   att.POI.Address,
						Available: true,
					},
				})
				continue
			}
			key := strings.ToLower(att.Kind) + ":" + att.RefID
			var cardDTO *EmbedCardDTO
			if card, ok := embedCards[key]; ok {
				reason := card.Reason
				if !card.Available && reason == "" {
					reason = "unavailable"
				}
				cardDTO = &EmbedCardDTO{
					Kind:       card.Kind,
					ID:         card.ID,
					Title:      card.Title,
					Summary:    card.Summary,
					CoverURL:   card.CoverURL,
					AuthorUID:  card.AuthorUID,
					AuthorName: card.AuthorName,
					Available:  card.Available,
					Reason:     reason,
				}
			} else {
				cardDTO = &EmbedCardDTO{
					Kind:      att.Kind,
					ID:        att.RefID,
					Available: false,
					Reason:    "unavailable",
				}
			}
			dto.Attachments = append(dto.Attachments, AttachmentDTO{
				Kind:  att.Kind,
				RefID: att.RefID,
				Card:  cardDTO,
			})
		}

		// Hydrate repost parent & root targets or degrade cleanly to structured tombstone.
		if m.Repost != nil {
			rd := &RepostDTO{
				Mode:           m.Repost.Mode,
				ParentMomentID: m.Repost.ParentMomentID,
				RootMomentID:   m.Repost.RootMomentID,
			}
			projectTarget := func(targetID string) (*RepostSummaryDTO, *RepostTombstoneDTO) {
				if targetID == "" {
					return nil, &RepostTombstoneDTO{Unavailable: true, Reason: "deleted"}
				}
				target, found := repostTargets[targetID]
				if !found {
					return nil, &RepostTombstoneDTO{Unavailable: true, Reason: "deleted"}
				}
				allowed, reason, visErr := chk.CanView(ctx, viewerAccountID, target, false)
				if visErr != nil {
					return nil, &RepostTombstoneDTO{Unavailable: true, Reason: "unavailable"}
				}
				if !allowed {
					if reason == "" {
						reason = "unavailable"
					}
					return nil, &RepostTombstoneDTO{Unavailable: true, Reason: reason}
				}
				var cover string
				for _, tm := range target.Media {
					if tm.ImageKey != "" {
						cover = tm.ImageKey
						break
					}
				}
				sum := &RepostSummaryDTO{
					MomentID:   target.MomentID,
					AuthorUID:  target.AuthorUID,
					Kind:       target.Kind,
					Title:      target.Title,
					Body:       target.Body,
					CoverURL:   cover,
					MediaCount: len(target.Media),
					Visibility: target.Visibility,
					CreatedAt:  formatMillis(target.CreatedAt),
				}
				if prof, ok := authorCards[target.AuthorAccountID]; ok {
					sum.AuthorUsername = prof.Username
					sum.AuthorNickname = prof.Nickname
					sum.AuthorAvatar = prof.Avatar
					if sum.AuthorUID == 0 {
						sum.AuthorUID = prof.UID
					}
				}
				return sum, nil
			}

			rootSum, rootTomb := projectTarget(m.Repost.RootMomentID)
			rd.Root = rootSum
			if m.Repost.ParentMomentID == m.Repost.RootMomentID {
				rd.Parent = rootSum
				rd.Tombstone = rootTomb
			} else {
				parentSum, parentTomb := projectTarget(m.Repost.ParentMomentID)
				rd.Parent = parentSum
				if rootTomb != nil {
					rd.Tombstone = rootTomb
				} else if parentTomb != nil {
					rd.Tombstone = parentTomb
				}
			}
			dto.Repost = rd
		}

		out = append(out, dto)
	}
	return out
}

func resolveCommercialDisclosure(selfFlag bool, selfLabel string, ext WorkDisclosure) *CommercialDisclosureDTO {
	trimmedSelf := strings.TrimSpace(selfLabel)
	if ext.Locked || ext.ContainsCommercialPromotion {
		label := strings.TrimSpace(ext.DisclosureLabel)
		if label == "" {
			label = trimmedSelf
		}
		return &CommercialDisclosureDTO{
			ContainsCommercialPromotion: true,
			DisclosureLabel:             label,
			BrandDealID:                 strings.TrimSpace(ext.BrandDealID),
			BrandName:                   strings.TrimSpace(ext.BrandName),
			Locked:                      ext.Locked,
		}
	}
	if selfFlag || trimmedSelf != "" {
		return &CommercialDisclosureDTO{
			ContainsCommercialPromotion: selfFlag,
			DisclosureLabel:             trimmedSelf,
			Locked:                      false,
		}
	}
	return nil
}
