// Package httpapi implements the HTTP transport adapters for domains.visualworks.
package httpapi

import (
	"context"
	"errors"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/geoip"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/internal/visibility"
)

const (
	maxTitleRunes        = 120
	maxDescriptionRunes  = 5000
	maxSummaryRunes      = 2000
	maxCaptionRunes      = 500
	maxNoteRunes         = 200
	maxRejectReasonRunes = 500
	maxTopics            = 10
	maxTopicRunes        = 40
	maxTagIDs            = 20
	permAdminModerate    = "admin.visualworks.moderate"
)

var (
	actionAdminApprove     = audit.Define("visualworks.admin.approve")
	actionAdminReject      = audit.Define("visualworks.admin.reject")
	actionOriginalDownload = audit.Define("visualworks.original.download")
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

// ImageProcessEnqueueInput structurally matches assets.processing@1.0.0.
type ImageProcessEnqueueInput = struct {
	AssetKey          string
	Owner             string
	Purpose           string
	ExtractEXIF       bool
	StripGPS          bool
	ExtractPalette    bool
	PaletteMaxColors  int
	ScrubOriginalEXIF bool
	WatermarkEnabled  bool
	WatermarkText     string
	WatermarkOpacity  float64
}

// ImageProcessorEnqueuer structurally matches assets.processing@1.0.0.
type ImageProcessorEnqueuer interface {
	EnqueueImageProcess(ctx context.Context, in ImageProcessEnqueueInput) (string, error)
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

// TopicRef structurally matches topics.ensure@1.0.0.
type TopicRef = struct {
	TopicID        string
	Name           string
	NormalizedName string
	Created        bool
}

// EnsureTopicResult structurally matches topics.ensure@1.0.0.
type EnsureTopicResult = struct {
	Topics      []TopicRef
	LinkedCount int
}

// TopicEnsurer structurally matches topics.ensure@1.0.0.
type TopicEnsurer interface {
	EnsureTopics(ctx context.Context, rawNames []string, creatorAccountID string, creatorUID int64) (EnsureTopicResult, error)
	ExtractAndEnsure(ctx context.Context, text string, creatorAccountID string, creatorUID int64) (EnsureTopicResult, error)
	EnsureAndLinkWork(ctx context.Context, rawNames []string, workKind, workID, authorAccountID string, authorUID int64, engagement int64, publishedAt int64) (EnsureTopicResult, error)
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

// Handlers binds all HTTP routes owned by domains.visualworks.
type Handlers struct {
	Store         api.Store
	Guard         Guard
	Responder     transport.Responder
	PurposeUpload PurposeUploadSigner
	AssetMeta     api.AssetMetadataReader
	Processing    ImageProcessorEnqueuer
	Objects       objectstore.Store
	Entitlements  entitlement.Evaluator
	Tags          TagResolver
	Topics        TopicEnsurer
	Privacy       visibility.InteractionPrivacyReader
	Profiles      ProfileCards
	Following     visibility.Following
	Blocking      visibility.BlockRelations
	ContentPolicy ContentPolicy
	ContentFilter contentfilter.Checker
	RuntimeCfg    runtimecfg.Reader
	PeerExtractor geoip.PeerExtractor
	GeoIP         geoip.Lookup
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
}

func (h Handlers) checker() visibility.Checker {
	return visibility.Checker{
		Following:    h.Following,
		Blocking:     h.Blocking,
		Entitlements: h.Entitlements,
		Privacy:      h.Privacy,
	}
}

func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodPost, Path: "/api/v1/visual-works/upload-sessions", Handle: h.Guard.RequireActiveSession(h.createUploadSession)},
		{Method: http.MethodPost, Path: "/api/v1/visual-works", Handle: h.Guard.RequireActiveSession(h.createWork)},
		{Method: http.MethodGet, Path: "/api/v1/visual-works", Handle: h.Guard.Optional(h.listPublicWorks)},
		{Method: http.MethodGet, Path: "/api/v1/me/visual-works", Handle: h.Guard.RequireSession(h.listMyWorks)},
		{Method: http.MethodGet, Path: "/api/v1/visual-works/{workId}", Handle: h.Guard.Optional(h.getWork)},
		{Method: http.MethodPatch, Path: "/api/v1/visual-works/{workId}", Handle: h.Guard.RequireActiveSession(h.updateWork)},
		{Method: http.MethodDelete, Path: "/api/v1/visual-works/{workId}", Handle: h.Guard.RequireSession(h.deleteWork)},
		{Method: http.MethodGet, Path: "/api/v1/visual-works/{workId}/navigation", Handle: h.Guard.Optional(h.getNavigation)},
		{Method: http.MethodPost, Path: "/api/v1/visual-works/{workId}/pages/{pageId}/original-download", Handle: h.Guard.Optional(h.presignOriginalDownload)},
		{Method: http.MethodPost, Path: "/api/v1/manga-series", Handle: h.Guard.RequireActiveSession(h.createSeries)},
		{Method: http.MethodGet, Path: "/api/v1/manga-series", Handle: h.Guard.Optional(h.listSeries)},
		{Method: http.MethodGet, Path: "/api/v1/manga-series/{seriesId}", Handle: h.Guard.Optional(h.getSeries)},
		{Method: http.MethodPatch, Path: "/api/v1/manga-series/{seriesId}", Handle: h.Guard.RequireActiveSession(h.updateSeries)},
		{Method: http.MethodDelete, Path: "/api/v1/manga-series/{seriesId}", Handle: h.Guard.RequireSession(h.deleteSeries)},
		{Method: http.MethodGet, Path: "/api/v1/manga-series/{seriesId}/directory", Handle: h.Guard.Optional(h.getSeriesDirectory)},
		{Method: http.MethodGet, Path: "/api/v1/admin/visual-works", Permission: permAdminModerate, Handle: h.Guard.RequirePermission(permAdminModerate, h.adminListWorks)},
		{Method: http.MethodPost, Path: "/api/v1/admin/visual-works/{workId}/approve", Permission: permAdminModerate, Handle: h.Guard.RequirePermission(permAdminModerate, h.adminApproveWork)},
		{Method: http.MethodPost, Path: "/api/v1/admin/visual-works/{workId}/reject", Permission: permAdminModerate, Handle: h.Guard.RequirePermission(permAdminModerate, h.adminRejectWork)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "visualworks"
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
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "visualworks.rate_limited", nil)
}

func (h Handlers) loadConfig(ctx context.Context) config.Settings {
	return config.Load(ctx, h.RuntimeCfg)
}

func (h Handlers) nowMillis() int64 {
	return clock.Now(h.Clock).UnixMilli()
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
	cc := strings.TrimSpace(loc.CountryCode)
	reg := strings.TrimSpace(loc.DisplayRegion())
	if cc == "" && reg == "" {
		return nil
	}
	return &api.IPRegion{CountryCode: cc, RegionName: reg}
}

func validImageContentType(ct string) bool {
	switch strings.ToLower(strings.TrimSpace(ct)) {
	case "image/jpeg", "image/jpg", "image/png", "image/webp", "image/gif",
		"image/avif", "image/heic", "image/heif", "image/tiff", "image/x-adobe-dng":
		return true
	default:
		return false
	}
}

func sanitizeTagIDs(raw []int64) ([]int64, bool) {
	if len(raw) > maxTagIDs {
		return nil, false
	}
	seen := make(map[int64]struct{}, len(raw))
	out := make([]int64, 0, len(raw))
	for _, id := range raw {
		if id <= 0 {
			return nil, false
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out, true
}

func sanitizeTopics(raw []string) ([]string, bool) {
	if len(raw) > maxTopics {
		return nil, false
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, t := range raw {
		clean := strings.TrimSpace(strings.Trim(strings.TrimSpace(t), "#"))
		if clean == "" || utf8.RuneCountInString(clean) > maxTopicRunes {
			return nil, false
		}
		lower := strings.ToLower(clean)
		if _, dup := seen[lower]; dup {
			continue
		}
		seen[lower] = struct{}{}
		out = append(out, clean)
	}
	return out, true
}

func validatePages(raw []WorkPageInput, maxPages int) ([]api.WorkPage, bool) {
	if len(raw) == 0 || len(raw) > maxPages {
		return nil, false
	}
	out := make([]api.WorkPage, 0, len(raw))
	for i, p := range raw {
		key := strings.TrimSpace(p.AssetKey)
		if !objectstore.ValidObjectKey(key) {
			return nil, false
		}
		caption := strings.TrimSpace(p.Caption)
		if utf8.RuneCountInString(caption) > maxCaptionRunes {
			return nil, false
		}
		if p.Width < 0 || p.Height < 0 {
			return nil, false
		}
		out = append(out, api.WorkPage{
			PageID:    strings.TrimSpace(p.PageID),
			PageOrder: i + 1,
			AssetKey:  key,
			Caption:   caption,
			Width:     p.Width,
			Height:    p.Height,
		})
	}
	return out, true
}

func validateCommentPolicy(in *CommentPolicyInput) (api.CommentPolicy, bool) {
	if in == nil {
		return api.CommentPolicy{Mode: api.CommentPolicyOpen}, true
	}
	mode := strings.ToLower(strings.TrimSpace(in.Mode))
	if mode == "" {
		mode = api.CommentPolicyOpen
	}
	if !api.ValidCommentPolicyMode(mode) {
		return api.CommentPolicy{}, false
	}
	if mode == api.CommentPolicyFollowersMinDays {
		if in.MinFollowDays < 1 || in.MinFollowDays > 3650 {
			return api.CommentPolicy{}, false
		}
		return api.CommentPolicy{Mode: mode, MinFollowDays: in.MinFollowDays}, true
	}
	return api.CommentPolicy{Mode: mode}, true
}

func validateCommercialDisclosure(in *CommercialDisclosureInput) (*api.CommercialDisclosure, bool) {
	if in == nil {
		return nil, true
	}
	label := strings.TrimSpace(in.DisclosureLabel)
	dealID := strings.TrimSpace(in.BrandDealID)
	brand := strings.TrimSpace(in.BrandName)
	if utf8.RuneCountInString(label) > maxNoteRunes || len(dealID) > 128 || utf8.RuneCountInString(brand) > maxTitleRunes {
		return nil, false
	}
	return &api.CommercialDisclosure{
		ContainsCommercialPromotion: in.ContainsCommercialPromotion,
		DisclosureLabel:             label,
		BrandDealID:                 dealID,
		BrandName:                   brand,
	}, true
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

func parseOptionalBool(raw string) (val bool, set bool, ok bool) {
	trimmed := strings.TrimSpace(strings.ToLower(raw))
	if trimmed == "" {
		return false, false, true
	}
	switch trimmed {
	case "true", "1":
		return true, true, true
	case "false", "0":
		return false, true, true
	default:
		return false, true, false
	}
}

func parseCSVInt64(raw string, maxCount int) ([]int64, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, true
	}
	parts := strings.Split(trimmed, ",")
	if len(parts) > maxCount {
		return nil, false
	}
	seen := make(map[int64]struct{}, len(parts))
	out := make([]int64, 0, len(parts))
	for _, part := range parts {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		id, err := strconv.ParseInt(p, 10, 64)
		if err != nil || id <= 0 {
			return nil, false
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out, true
}

func (h Handlers) resolveBlockedLists(ctx context.Context, viewerAccountID string) (authors []string, tagIDs []int64, textBlocked func(string) bool) {
	if viewerAccountID == "" || h.ContentPolicy == nil {
		return nil, nil, nil
	}
	if rules, err := h.ContentPolicy.ForAccount(ctx, viewerAccountID); err == nil {
		for _, a := range rules.Authors {
			if a != nil && strings.TrimSpace(*a) != "" {
				authors = append(authors, strings.TrimSpace(*a))
			}
		}
		for _, t := range rules.Tags {
			if !math.IsNaN(t) && !math.IsInf(t, 0) && t > 0 {
				tagIDs = append(tagIDs, int64(t))
			}
		}
	}
	if fn, err := h.ContentPolicy.TextFilter(ctx, viewerAccountID); err == nil {
		textBlocked = fn
	}
	return authors, tagIDs, textBlocked
}

func (h Handlers) hydrateAuthorsAndTags(ctx context.Context, r *http.Request, accountIDs []string, tagIDs []int64) (map[string]ProfileCard, map[int64]ResolvedTagCard) {
	authors := map[string]ProfileCard{}
	if h.Profiles != nil && len(accountIDs) > 0 {
		if cards, err := h.Profiles.BatchByAccountIDs(ctx, accountIDs); err == nil && cards != nil {
			authors = cards
		}
	}
	tags := map[int64]ResolvedTagCard{}
	if h.Tags != nil && len(tagIDs) > 0 {
		if cards, err := h.Tags.BatchCardsLocalized(ctx, tagIDs, transport.AcceptedLocales(r.Context())); err == nil && cards != nil {
			tags = cards
		}
	}
	return authors, tags
}

// overlayAndSyncExtendedMetadata checks assets.metadata@1 for freshly processed EXIF, dominant
// color palettes, variants, and scrubbed keys, overlaying them onto w and persisting changes back.
func (h Handlers) overlayAndSyncExtendedMetadata(ctx context.Context, w *api.VisualWork) {
	if h.AssetMeta == nil || len(w.Pages) == 0 {
		return
	}
	keys := make([]string, 0, len(w.Pages))
	for _, p := range w.Pages {
		if p.AssetKey != "" {
			keys = append(keys, p.AssetKey)
		}
	}
	if len(keys) == 0 {
		return
	}
	metaMap, err := h.AssetMeta.BatchExtendedMetadata(ctx, keys)
	if err != nil || len(metaMap) == 0 {
		return
	}
	changed := false
	for i := range w.Pages {
		p := &w.Pages[i]
		m, ok := metaMap[p.AssetKey]
		if !ok {
			continue
		}
		if m.Width > 0 && m.Height > 0 && (p.Width != m.Width || p.Height != m.Height) {
			p.Width = m.Width
			p.Height = m.Height
			changed = true
		}
		if m.BlurHash != "" && p.BlurHash != m.BlurHash {
			p.BlurHash = m.BlurHash
			changed = true
		}
		if m.Status != "" && p.ProcessingStatus != m.Status {
			p.ProcessingStatus = m.Status
			changed = true
		}
		if len(m.Variants) > 0 && len(p.Variants) != len(m.Variants) {
			vars := make([]api.ImageVariant, 0, len(m.Variants))
			for _, v := range m.Variants {
				vars = append(vars, api.ImageVariant{
					Preset: v.Preset,
					Format: v.Format,
					Width:  v.Width,
					Height: v.Height,
					Key:    v.Key,
					Bytes:  v.Bytes,
				})
			}
			p.Variants = vars
			changed = true
		}
		if m.EXIF != nil && p.EXIF == nil {
			p.EXIF = &api.EXIFData{
				CameraMake:   m.EXIF.Make,
				CameraModel:  m.EXIF.Model,
				LensModel:    m.EXIF.LensModel,
				FocalLength:  m.EXIF.FocalLength,
				Aperture:     m.EXIF.Aperture,
				ExposureTime: m.EXIF.ExposureTime,
				ISO:          m.EXIF.ISO,
				TakenAt:      m.EXIF.TakenAt,
				Orientation:  m.EXIF.Orientation,
				ColorSpace:   m.EXIF.ColorSpace,
				HasGPS:       m.EXIF.HasGPS,
				GPSScrubbed:  m.EXIF.GPSScrubbed,
			}
			changed = true
		}
		if len(m.DominantColors) > 0 {
			var norm []string
			seen := map[string]struct{}{}
			for _, c := range m.DominantColors {
				if hex, ok := api.NormalizeColorHex(c); ok {
					if _, dup := seen[hex]; !dup {
						seen[hex] = struct{}{}
						norm = append(norm, hex)
					}
				}
			}
			if len(norm) > 0 && !slices.Equal(p.DominantColors, norm) {
				p.DominantColors = norm
				p.PrimaryColorHex = norm[0]
				changed = true
			}
		}
		if m.EXIFScrubbed && !p.EXIFScrubbed {
			p.EXIFScrubbed = true
			changed = true
		}
		if m.ScrubbedKey != "" && p.ScrubbedKey != m.ScrubbedKey {
			p.ScrubbedKey = m.ScrubbedKey
			changed = true
		}
	}
	if !changed {
		return
	}
	seen := map[string]struct{}{}
	var workColors []string
	for _, p := range w.Pages {
		for _, c := range p.DominantColors {
			if _, dup := seen[c]; !dup {
				seen[c] = struct{}{}
				workColors = append(workColors, c)
			}
		}
	}
	w.DominantColors = workColors
	if len(w.Pages) > 0 && w.Pages[0].PrimaryColorHex != "" {
		w.PrimaryColorHex = w.Pages[0].PrimaryColorHex
	} else if len(workColors) > 0 {
		w.PrimaryColorHex = workColors[0]
	}
	_ = h.Store.SyncPagesMetadata(ctx, w.WorkID, w.Pages, w.DominantColors, w.PrimaryColorHex, h.nowMillis()) // Best-effort cache sync after lazy hydration.
}

func (h Handlers) enqueuePageProcessing(ctx context.Context, owner string, w api.VisualWork, cfg config.Settings, onlyKeys map[string]bool) {
	if h.Processing == nil {
		return
	}
	var wmEnabled bool
	var wmText string
	var wmOpacity float64
	if h.Privacy != nil {
		if priv, err := h.Privacy.InteractionPrivacy(ctx, owner); err == nil {
			wmEnabled = priv.DefaultWatermarkEnabled
			wmText = priv.WatermarkText
			if wmEnabled {
				wmOpacity = 0.35
			}
		}
	}
	purpose := api.PurposeForKind(w.Kind)
	for _, p := range w.Pages {
		if p.AssetKey == "" {
			continue
		}
		if onlyKeys != nil && !onlyKeys[p.AssetKey] {
			continue
		}
		_, _ = h.Processing.EnqueueImageProcess(ctx, ImageProcessEnqueueInput{
			AssetKey:          p.AssetKey,
			Owner:             owner,
			Purpose:           purpose,
			ExtractEXIF:       true,
			StripGPS:          cfg.DefaultStripGPS,
			ExtractPalette:    true,
			PaletteMaxColors:  cfg.PaletteMaxColors,
			ScrubOriginalEXIF: w.ScrubOriginalExif,
			WatermarkEnabled:  wmEnabled,
			WatermarkText:     wmText,
			WatermarkOpacity:  wmOpacity,
		}) // Best-effort asynchronous media-worker job enqueue; GET performs fallback hydration.
	}
}

func (h Handlers) applyAuthorIndexingHeaders(ctx context.Context, w http.ResponseWriter, authorAccountID string, nonPublic bool) {
	disallowSearch := nonPublic
	disallowAI := false
	if h.Privacy != nil && authorAccountID != "" {
		if priv, err := h.Privacy.InteractionPrivacy(ctx, authorAccountID); err == nil {
			disallowSearch = disallowSearch || priv.DisallowSearchIndexing
			disallowAI = priv.DisallowAICrawling
		}
	}
	transport.ApplyIndexingHeaders(w.Header(), disallowSearch, disallowAI)
}

func (h Handlers) createUploadSession(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	cfg := h.loadConfig(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.feature_disabled")
		return
	}
	release, originOK, allowed, retryAfter := admission.BeginSigningWithRetry(r.Context(), h.Admission, admission.VerifiedUUID(principal.AccountID))
	defer release()
	if !originOK {
		h.writeErr(w, r, http.StatusForbidden, "visualworks.origin_forbidden")
		return
	}
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	if h.PurposeUpload == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.storage_unavailable")
		return
	}

	var req UploadSessionRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	purpose := strings.ToLower(strings.TrimSpace(req.Purpose))
	if !api.ValidPurpose(purpose) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "purpose", Code: "validation.invalid_enum", Message: "unsupported visual work upload purpose",
		})
		return
	}
	ct := strings.ToLower(strings.TrimSpace(req.ContentType))
	if !validImageContentType(ct) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "contentType", Code: "validation.invalid_format", Message: "unsupported image contentType",
		})
		return
	}
	maxBytes := req.FileSizeBytes
	if maxBytes == 0 {
		maxBytes = cfg.MaxOriginalFileBytes
	}
	if maxBytes < 0 || maxBytes > cfg.MaxOriginalFileBytes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "fileSizeBytes", Code: "validation.out_of_range",
			Params:  map[string]any{"min": 1, "max": cfg.MaxOriginalFileBytes},
			Message: "fileSizeBytes exceeds configured limit",
		})
		return
	}

	grant, err := h.PurposeUpload.SignDirectUpload(r.Context(), principal.AccountID, purpose, ct, maxBytes)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.storage_unavailable")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.Created(w, r, UploadSessionDTO{
		AssetKey:  grant.AssetKey,
		Purpose:   purpose,
		UploadURL: grant.UploadURL,
		Method:    grant.Method,
		Headers:   grant.Headers,
		ExpiresAt: formatTimestamp(grant.ExpiresAt),
		MaxBytes:  maxBytes,
	})
}

func (h Handlers) createWork(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	cfg := h.loadConfig(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.feature_disabled")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(principal.AccountID))
	defer release()
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}

	var req CreateWorkRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}

	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	if !api.ValidKind(kind) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "kind", Code: "validation.invalid_enum", Message: "kind must be illustration, manga, or photo",
		})
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" || utf8.RuneCountInString(title) > maxTitleRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "title", Code: "validation.invalid_length", Message: "title is required and bounded",
		})
		return
	}
	desc := strings.TrimSpace(req.Description)
	if utf8.RuneCountInString(desc) > maxDescriptionRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "description", Code: "validation.invalid_length", Message: "description exceeds maximum length",
		})
		return
	}
	coverKey := strings.TrimSpace(req.CoverKey)
	if coverKey != "" && !objectstore.ValidObjectKey(coverKey) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "coverKey", Code: "validation.invalid_format", Message: "invalid coverKey",
		})
		return
	}

	seriesID := strings.TrimSpace(req.SeriesID)
	readingDir := strings.ToLower(strings.TrimSpace(req.ReadingDirection))
	if kind != api.KindManga {
		if seriesID != "" || req.VolumeNumber != 0 || req.ChapterNumber != 0 || readingDir != "" {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "seriesId", Code: "validation.invalid_field", Message: "manga serialization fields are only allowed when kind is manga",
			})
			return
		}
	} else {
		if req.VolumeNumber < 0 || req.ChapterNumber < 0 || math.IsNaN(req.ChapterNumber) || math.IsInf(req.ChapterNumber, 0) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "chapterNumber", Code: "validation.out_of_range", Message: "volumeNumber and chapterNumber must be non-negative",
			})
			return
		}
		if readingDir != "" && !api.ValidReadingDirection(readingDir) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "readingDirection", Code: "validation.invalid_enum", Message: "readingDirection must be webtoon, rtl, or ltr",
			})
			return
		}
		if readingDir == "" && seriesID == "" {
			readingDir = api.ReadingDirectionRTL
		}
	}

	maxPages := cfg.MaxPagesPerPortfolio
	if kind == api.KindManga {
		maxPages = cfg.MaxPagesPerMangaChapter
	}
	pages, ok := validatePages(req.Pages, maxPages)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "pages", Code: "validation.out_of_range",
			Params:  map[string]any{"min": 1, "max": maxPages},
			Message: "pages count or page assetKey is invalid",
		})
		return
	}

	tagIDs, ok := sanitizeTagIDs(req.TagIDs)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "tagIds", Code: "validation.invalid_format", Message: "invalid tagIds",
		})
		return
	}
	if h.Tags != nil && len(tagIDs) > 0 {
		if canon, err := h.Tags.CanonicalizeIDs(r.Context(), tagIDs); err == nil {
			tagIDs = canon
		}
	}

	topics, ok := sanitizeTopics(req.Topics)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "topics", Code: "validation.invalid_format", Message: "invalid topics",
		})
		return
	}

	sensitivity := strings.ToLower(strings.TrimSpace(req.SensitivityRating))
	if sensitivity == "" {
		sensitivity = api.SensitivityAllAges
	}
	if !api.ValidSensitivityRating(sensitivity) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "sensitivityRating", Code: "validation.invalid_enum", Message: "invalid sensitivityRating",
		})
		return
	}
	spoilerReason := strings.TrimSpace(req.SpoilerReason)
	if utf8.RuneCountInString(spoilerReason) > maxNoteRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "spoilerReason", Code: "validation.invalid_length", Message: "spoilerReason exceeds maximum length",
		})
		return
	}

	aigc := strings.ToLower(strings.TrimSpace(req.AIGCDeclaration))
	if aigc == "" {
		aigc = api.AIGCNone
	}
	if !api.ValidAIGCDeclaration(aigc) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "aigcDeclaration", Code: "validation.invalid_enum", Message: "invalid aigcDeclaration",
		})
		return
	}
	aigcNote := strings.TrimSpace(req.AIGCModelNote)
	if utf8.RuneCountInString(aigcNote) > maxNoteRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "aigcModelNote", Code: "validation.invalid_length", Message: "aigcModelNote exceeds maximum length",
		})
		return
	}

	vis := strings.ToLower(strings.TrimSpace(req.Visibility))
	if vis == "" {
		vis = api.VisibilityPublic
	}
	if !api.ValidVisibility(vis) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "visibility", Code: "validation.invalid_enum", Message: "invalid visibility",
		})
		return
	}
	tierID := strings.TrimSpace(req.RequiredTierID)
	if len(tierID) > 128 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "requiredTierId", Code: "validation.invalid_length", Message: "requiredTierId exceeds maximum length",
		})
		return
	}

	dlPolicy := strings.ToLower(strings.TrimSpace(req.DownloadPolicy))
	if dlPolicy == "" {
		dlPolicy = api.DownloadPolicyInheritProfile
	}
	if !api.ValidDownloadPolicy(dlPolicy) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "downloadPolicy", Code: "validation.invalid_enum", Message: "invalid downloadPolicy",
		})
		return
	}

	scrubExif := cfg.DefaultScrubExif
	if req.ScrubOriginalExif != nil {
		scrubExif = *req.ScrubOriginalExif
	}

	cd, ok := validateCommercialDisclosure(req.CommercialDisclosure)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "commercialDisclosure", Code: "validation.invalid_format", Message: "invalid commercialDisclosure",
		})
		return
	}

	cp, ok := validateCommentPolicy(req.CommentPolicy)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "commentPolicy", Code: "validation.invalid_format", Message: "invalid commentPolicy",
		})
		return
	}

	ageRating, ok := validateAgeRating(req.AgeRating)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "ageRating", Code: "validation.invalid_enum", Message: "invalid ageRating",
		})
		return
	}

	// Content filter enforcement across user-submitted text fields.
	status := api.StatusPublished
	titleDec := contentfilter.Check(r.Context(), h.ContentFilter, title)
	descDec := contentfilter.Check(r.Context(), h.ContentFilter, desc)
	noteDec := contentfilter.Check(r.Context(), h.ContentFilter, spoilerReason+"\n"+aigcNote)
	if titleDec.Action == contentfilter.ActionReject || descDec.Action == contentfilter.ActionReject || noteDec.Action == contentfilter.ActionReject {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.content_rejected")
		return
	}
	if titleDec.Action == contentfilter.ActionMask {
		title = titleDec.Sanitized
	}
	if descDec.Action == contentfilter.ActionMask {
		desc = descDec.Sanitized
	}
	if titleDec.Action == contentfilter.ActionSilentQueue || descDec.Action == contentfilter.ActionSilentQueue || noteDec.Action == contentfilter.ActionSilentQueue {
		status = api.StatusPending
	}
	if cfg.RequireModerationForSensitive && sensitivity == api.SensitivitySensitiveMask {
		status = api.StatusPending
	}

	youthApproved := sensitivity == api.SensitivityAllAges && ageRating == access.RatingAll

	created, err := h.Store.CreateWork(r.Context(), api.CreateWorkInput{
		AuthorAccountID:      principal.AccountID,
		AuthorUID:            principal.UID,
		Kind:                 kind,
		Title:                title,
		Description:          desc,
		CoverKey:             coverKey,
		SeriesID:             seriesID,
		VolumeNumber:         req.VolumeNumber,
		ChapterNumber:        req.ChapterNumber,
		ReadingDirection:     readingDir,
		Pages:                pages,
		TagIDs:               tagIDs,
		Topics:               topics,
		SensitivityRating:    sensitivity,
		SpoilerReason:        spoilerReason,
		AIGCDeclaration:      aigc,
		AIGCModelNote:        aigcNote,
		Visibility:           vis,
		RequiredTierID:       tierID,
		DownloadPolicy:       dlPolicy,
		ScrubOriginalExif:    scrubExif,
		CommercialDisclosure: cd,
		CommentPolicy:        cp,
		Status:               status,
		AgeRating:            ageRating,
		YouthPoolApproved:    youthApproved,
		IPRegion:             h.resolveIPRegion(r),
		Now:                  h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}

	h.enqueuePageProcessing(r.Context(), principal.AccountID, created, cfg, nil)

	if h.Topics != nil && len(created.Topics) > 0 && created.Status == api.StatusPublished {
		_, _ = h.Topics.EnsureAndLinkWork(r.Context(), created.Topics, "visual_work", created.WorkID, principal.AccountID, principal.UID, 0, created.CreatedAt) // Best-effort topic link; work creation remains authoritative.
	}

	authors, tags := h.hydrateAuthorsAndTags(r.Context(), r, []string{created.AuthorAccountID}, created.TagIDs)
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.Created(w, r, toWorkDTO(created, authors, tags))
}

func (h Handlers) listPublicWorks(w http.ResponseWriter, r *http.Request, principal *access.Principal) {
	cfg := h.loadConfig(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.feature_disabled")
		return
	}
	var subj admission.Subject
	viewerID := ""
	if principal != nil {
		viewerID = principal.AccountID
		subj = admission.VerifiedUUID(viewerID)
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Lookup, subj)
	defer release()
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}

	comp, err := h.Guard.EvaluateCompliance(r.Context(), principal, access.RatingAll, true)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.service_unavailable")
		return
	}

	q := r.URL.Query()
	pageCfg, pageErrs := transport.ParseOffsetPage(q, 20, 100, nil, "", "desc")
	if len(pageErrs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", pageErrs...)
		return
	}

	kind := strings.ToLower(strings.TrimSpace(q.Get("kind")))
	if kind != "" && !api.ValidKind(kind) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "kind", Code: "validation.invalid_enum", Message: "invalid kind filter",
		})
		return
	}
	sensitivity := strings.ToLower(strings.TrimSpace(q.Get("sensitivity")))
	if sensitivity != "" && !api.ValidSensitivityRating(sensitivity) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "sensitivity", Code: "validation.invalid_enum", Message: "invalid sensitivity filter",
		})
		return
	}
	excludeAIGC, excludeSet, ok := parseOptionalBool(q.Get("excludeAigc"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "excludeAigc", Code: "validation.invalid_boolean", Message: "excludeAigc must be boolean",
		})
		return
	}
	aigcOnly, aigcOnlySet, ok := parseOptionalBool(q.Get("aigcOnly"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "aigcOnly", Code: "validation.invalid_boolean", Message: "aigcOnly must be boolean",
		})
		return
	}
	if excludeAIGC && aigcOnly {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "aigcOnly", Code: "validation.conflicting_parameters", Message: "excludeAigc and aigcOnly cannot both be true",
		})
		return
	}

	colorHex := ""
	if rawColor := strings.TrimSpace(q.Get("colorHex")); rawColor != "" {
		norm, ok := api.NormalizeColorHex(rawColor)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "colorHex", Code: "validation.invalid_format", Message: "colorHex must be #RGB or #RRGGBB",
			})
			return
		}
		colorHex = norm
	}

	tagIDs, ok := parseCSVInt64(q.Get("tagIds"), maxTagIDs)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "tagIds", Code: "validation.invalid_format", Message: "invalid tagIds filter",
		})
		return
	}
	if h.Tags != nil && len(tagIDs) > 0 {
		if expanded, err := h.Tags.ExpandQueryIDs(r.Context(), tagIDs, true); err == nil && len(expanded) > 0 {
			tagIDs = expanded
		}
	}

	var authorUID *int64
	if rawUID := strings.TrimSpace(q.Get("authorUid")); rawUID != "" {
		uid, err := strconv.ParseInt(rawUID, 10, 64)
		if err != nil || uid <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "authorUid", Code: "validation.invalid_integer", Message: "authorUid must be a positive integer",
			})
			return
		}
		authorUID = &uid
	}

	sortMode := strings.ToLower(strings.TrimSpace(q.Get("sort")))
	if sortMode == "" {
		sortMode = api.SortLatest
	}
	if sortMode != api.SortLatest && sortMode != api.SortPopular {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "sort", Code: "validation.invalid_enum", Message: "sort must be latest or popular",
		})
		return
	}

	var excludeGenerated, deprioritizeGenerated bool
	if !excludeSet && !aigcOnlySet {
		switch cfg.AIGCDefaultFilterMode {
		case api.AIGCFilterHideGenerated:
			excludeGenerated = true
		case api.AIGCFilterDeprioritize:
			deprioritizeGenerated = true
		}
	}

	blockedAuthors, blockedTagIDs, textBlocked := h.resolveBlockedLists(r.Context(), viewerID)

	items, total, err := h.Store.ListPublicWorks(r.Context(), api.PublicListQuery{
		Kind:                  kind,
		Sensitivity:           sensitivity,
		ExcludeAIGC:           excludeAIGC,
		ExcludeGeneratedAIGC:  excludeGenerated,
		DeprioritizeGenerated: deprioritizeGenerated,
		AIGCOnly:              aigcOnly,
		ColorHex:              colorHex,
		TagIDs:                tagIDs,
		AuthorUID:             authorUID,
		SeriesID:              strings.TrimSpace(q.Get("seriesId")),
		Sort:                  sortMode,
		YouthOnly:             comp.YouthOnly,
		ExcludedAuthors:       blockedAuthors,
		ExcludedTagIDs:        blockedTagIDs,
		Page:                  pageCfg.Page,
		PageSize:              pageCfg.PageSize,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.service_unavailable")
		return
	}

	filtered := make([]api.VisualWork, 0, len(items))
	var authorIDs []string
	var allTagIDs []int64
	for i := range items {
		wItem := items[i]
		if textBlocked != nil && (textBlocked(wItem.Title) || textBlocked(wItem.Description)) {
			continue
		}
		h.overlayAndSyncExtendedMetadata(r.Context(), &wItem)
		filtered = append(filtered, wItem)
		authorIDs = append(authorIDs, wItem.AuthorAccountID)
		allTagIDs = append(allTagIDs, wItem.TagIDs...)
	}

	authors, tags := h.hydrateAuthorsAndTags(r.Context(), r, authorIDs, allTagIDs)
	dtos := make([]VisualWorkDTO, 0, len(filtered))
	for _, wItem := range filtered {
		dtos = append(dtos, toWorkDTO(wItem, authors, tags))
	}

	hasMore := int64(pageCfg.Page)*int64(pageCfg.PageSize) < total
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, dtos, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pageCfg.Page,
			PageSize: pageCfg.PageSize,
			Total:    total,
			HasMore:  hasMore,
		},
	})
}

func (h Handlers) listMyWorks(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	cfg := h.loadConfig(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.feature_disabled")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Lookup, admission.VerifiedUUID(principal.AccountID))
	defer release()
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}

	q := r.URL.Query()
	pageCfg, pageErrs := transport.ParseOffsetPage(q, 20, 100, nil, "", "desc")
	if len(pageErrs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", pageErrs...)
		return
	}
	kind := strings.ToLower(strings.TrimSpace(q.Get("kind")))
	if kind != "" && !api.ValidKind(kind) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "kind", Code: "validation.invalid_enum", Message: "invalid kind filter",
		})
		return
	}
	status := strings.ToLower(strings.TrimSpace(q.Get("status")))
	if status != "" && status != api.StatusPublished && status != api.StatusPending && status != api.StatusRejected {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "status", Code: "validation.invalid_enum", Message: "invalid status filter",
		})
		return
	}

	items, total, err := h.Store.ListAuthorWorks(r.Context(), api.AuthorListQuery{
		AuthorAccountID: principal.AccountID,
		Kind:            kind,
		Status:          status,
		SeriesID:        strings.TrimSpace(q.Get("seriesId")),
		Page:            pageCfg.Page,
		PageSize:        pageCfg.PageSize,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.service_unavailable")
		return
	}

	var allTagIDs []int64
	for i := range items {
		h.overlayAndSyncExtendedMetadata(r.Context(), &items[i])
		allTagIDs = append(allTagIDs, items[i].TagIDs...)
	}
	authors, tags := h.hydrateAuthorsAndTags(r.Context(), r, []string{principal.AccountID}, allTagIDs)
	dtos := make([]VisualWorkDTO, 0, len(items))
	for _, it := range items {
		dtos = append(dtos, toWorkDTO(it, authors, tags))
	}

	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, dtos, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pageCfg.Page,
			PageSize: pageCfg.PageSize,
			Total:    total,
			HasMore:  int64(pageCfg.Page)*int64(pageCfg.PageSize) < total,
		},
	})
}

func (h Handlers) getWork(w http.ResponseWriter, r *http.Request, principal *access.Principal) {
	cfg := h.loadConfig(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.feature_disabled")
		return
	}
	var subj admission.Subject
	viewerID := ""
	if principal != nil {
		viewerID = principal.AccountID
		subj = admission.VerifiedUUID(viewerID)
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Lookup, subj)
	defer release()
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}

	workID := strings.TrimSpace(r.PathValue("workId"))
	if workID == "" {
		h.writeErr(w, r, http.StatusNotFound, "visualworks.not_found")
		return
	}
	work, err := h.Store.GetWork(r.Context(), workID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}

	canView, reason, err := h.checker().CanView(r.Context(), viewerID, work, true)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.service_unavailable")
		return
	}
	if !canView {
		switch reason {
		case "archived", "unavailable":
			h.writeErr(w, r, http.StatusNotFound, "visualworks.not_found")
		case "blocked":
			h.writeErr(w, r, http.StatusForbidden, "visualworks.blocked")
		default:
			h.writeErr(w, r, http.StatusForbidden, "visualworks.access_denied")
		}
		return
	}

	isAuthor := viewerID != "" && viewerID == work.AuthorAccountID
	if !isAuthor {
		comp, err := h.Guard.EvaluateCompliance(r.Context(), principal, access.RatingAll, true)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.service_unavailable")
			return
		}
		if comp.YouthOnly && work.SensitivityRating == api.SensitivitySensitiveMask {
			h.writeErr(w, r, http.StatusForbidden, "visualworks.youth_mode_restricted")
			return
		}
		youthEligible := work.YouthPoolApproved || work.SensitivityRating == api.SensitivityAllAges
		if _, ok := h.Guard.CheckCompliance(w, r, principal, work.AgeRating, youthEligible); !ok {
			return
		}
	}

	h.overlayAndSyncExtendedMetadata(r.Context(), &work)
	h.applyAuthorIndexingHeaders(r.Context(), w, work.AuthorAccountID, work.Visibility != api.VisibilityPublic)
	authors, tags := h.hydrateAuthorsAndTags(r.Context(), r, []string{work.AuthorAccountID}, work.TagIDs)
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, toWorkDTO(work, authors, tags))
}

func (h Handlers) updateWork(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	cfg := h.loadConfig(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.feature_disabled")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(principal.AccountID))
	defer release()
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}

	workID := strings.TrimSpace(r.PathValue("workId"))
	if workID == "" {
		h.writeErr(w, r, http.StatusNotFound, "visualworks.not_found")
		return
	}
	existing, err := h.Store.GetWork(r.Context(), workID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if existing.AuthorAccountID != principal.AccountID {
		h.writeErr(w, r, http.StatusForbidden, "visualworks.forbidden")
		return
	}

	var req UpdateWorkRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}

	in := api.UpdateWorkInput{
		WorkID:         workID,
		ActorAccountID: principal.AccountID,
		Now:            h.nowMillis(),
	}

	if req.Title != nil {
		t := strings.TrimSpace(*req.Title)
		if t == "" || utf8.RuneCountInString(t) > maxTitleRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "title", Code: "validation.invalid_length", Message: "invalid title length",
			})
			return
		}
		dec := contentfilter.Check(r.Context(), h.ContentFilter, t)
		if dec.Action == contentfilter.ActionReject {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.content_rejected")
			return
		}
		if dec.Action == contentfilter.ActionMask {
			t = dec.Sanitized
		}
		in.Title = &t
	}
	if req.Description != nil {
		d := strings.TrimSpace(*req.Description)
		if utf8.RuneCountInString(d) > maxDescriptionRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "description", Code: "validation.invalid_length", Message: "invalid description length",
			})
			return
		}
		dec := contentfilter.Check(r.Context(), h.ContentFilter, d)
		if dec.Action == contentfilter.ActionReject {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.content_rejected")
			return
		}
		if dec.Action == contentfilter.ActionMask {
			d = dec.Sanitized
		}
		in.Description = &d
	}
	if req.CoverKey != nil {
		ck := strings.TrimSpace(*req.CoverKey)
		if ck != "" && !objectstore.ValidObjectKey(ck) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "coverKey", Code: "validation.invalid_format", Message: "invalid coverKey",
			})
			return
		}
		in.CoverKey = &ck
	}
	if req.SeriesID != nil || req.VolumeNumber != nil || req.ChapterNumber != nil || req.ReadingDirection != nil {
		if existing.Kind != api.KindManga {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "seriesId", Code: "validation.invalid_field", Message: "manga serialization fields are only valid for manga works",
			})
			return
		}
		if req.SeriesID != nil {
			s := strings.TrimSpace(*req.SeriesID)
			in.SeriesID = &s
		}
		if req.VolumeNumber != nil {
			if *req.VolumeNumber < 0 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
					Field: "volumeNumber", Code: "validation.out_of_range", Message: "volumeNumber must be non-negative",
				})
				return
			}
			in.VolumeNumber = req.VolumeNumber
		}
		if req.ChapterNumber != nil {
			if *req.ChapterNumber < 0 || math.IsNaN(*req.ChapterNumber) || math.IsInf(*req.ChapterNumber, 0) {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
					Field: "chapterNumber", Code: "validation.out_of_range", Message: "chapterNumber must be non-negative",
				})
				return
			}
			in.ChapterNumber = req.ChapterNumber
		}
		if req.ReadingDirection != nil {
			rd := strings.ToLower(strings.TrimSpace(*req.ReadingDirection))
			if rd != "" && !api.ValidReadingDirection(rd) {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
					Field: "readingDirection", Code: "validation.invalid_enum", Message: "invalid readingDirection",
				})
				return
			}
			in.ReadingDirection = &rd
		}
	}

	var newlyAddedKeys map[string]bool
	if req.Pages != nil {
		maxPages := cfg.MaxPagesPerPortfolio
		if existing.Kind == api.KindManga {
			maxPages = cfg.MaxPagesPerMangaChapter
		}
		pages, ok := validatePages(*req.Pages, maxPages)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "pages", Code: "validation.out_of_range", Message: "invalid pages",
			})
			return
		}
		existingKeys := map[string]bool{}
		for _, p := range existing.Pages {
			existingKeys[p.AssetKey] = true
		}
		newlyAddedKeys = map[string]bool{}
		for _, p := range pages {
			if !existingKeys[p.AssetKey] {
				newlyAddedKeys[p.AssetKey] = true
			}
		}
		in.Pages = &pages
	}
	if req.TagIDs != nil {
		tids, ok := sanitizeTagIDs(*req.TagIDs)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "tagIds", Code: "validation.invalid_format", Message: "invalid tagIds",
			})
			return
		}
		if h.Tags != nil && len(tids) > 0 {
			if canon, err := h.Tags.CanonicalizeIDs(r.Context(), tids); err == nil {
				tids = canon
			}
		}
		in.TagIDs = &tids
	}
	if req.Topics != nil {
		topics, ok := sanitizeTopics(*req.Topics)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "topics", Code: "validation.invalid_format", Message: "invalid topics",
			})
			return
		}
		in.Topics = &topics
	}
	if req.SensitivityRating != nil {
		sr := strings.ToLower(strings.TrimSpace(*req.SensitivityRating))
		if !api.ValidSensitivityRating(sr) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "sensitivityRating", Code: "validation.invalid_enum", Message: "invalid sensitivityRating",
			})
			return
		}
		in.SensitivityRating = &sr
	}
	if req.SpoilerReason != nil {
		sr := strings.TrimSpace(*req.SpoilerReason)
		if utf8.RuneCountInString(sr) > maxNoteRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "spoilerReason", Code: "validation.invalid_length", Message: "invalid spoilerReason",
			})
			return
		}
		in.SpoilerReason = &sr
	}
	if req.AIGCDeclaration != nil {
		ad := strings.ToLower(strings.TrimSpace(*req.AIGCDeclaration))
		if !api.ValidAIGCDeclaration(ad) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "aigcDeclaration", Code: "validation.invalid_enum", Message: "invalid aigcDeclaration",
			})
			return
		}
		in.AIGCDeclaration = &ad
	}
	if req.AIGCModelNote != nil {
		note := strings.TrimSpace(*req.AIGCModelNote)
		if utf8.RuneCountInString(note) > maxNoteRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "aigcModelNote", Code: "validation.invalid_length", Message: "invalid aigcModelNote",
			})
			return
		}
		in.AIGCModelNote = &note
	}
	if req.Visibility != nil {
		v := strings.ToLower(strings.TrimSpace(*req.Visibility))
		if !api.ValidVisibility(v) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "visibility", Code: "validation.invalid_enum", Message: "invalid visibility",
			})
			return
		}
		in.Visibility = &v
	}
	if req.RequiredTierID != nil {
		tid := strings.TrimSpace(*req.RequiredTierID)
		if len(tid) > 128 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "requiredTierId", Code: "validation.invalid_length", Message: "invalid requiredTierId",
			})
			return
		}
		in.RequiredTierID = &tid
	}
	if req.DownloadPolicy != nil {
		dp := strings.ToLower(strings.TrimSpace(*req.DownloadPolicy))
		if !api.ValidDownloadPolicy(dp) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "downloadPolicy", Code: "validation.invalid_enum", Message: "invalid downloadPolicy",
			})
			return
		}
		in.DownloadPolicy = &dp
	}
	if req.ScrubOriginalExif != nil {
		in.ScrubOriginalExif = req.ScrubOriginalExif
	}
	if req.CommercialDisclosure.Set {
		in.CommercialDisclosureSet = true
		if !req.CommercialDisclosure.Null {
			val := req.CommercialDisclosure.Value
			cd, ok := validateCommercialDisclosure(&val)
			if !ok {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
					Field: "commercialDisclosure", Code: "validation.invalid_format", Message: "invalid commercialDisclosure",
				})
				return
			}
			in.CommercialDisclosure = cd
		}
	}
	if req.CommentPolicy != nil {
		cp, ok := validateCommentPolicy(req.CommentPolicy)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "commentPolicy", Code: "validation.invalid_format", Message: "invalid commentPolicy",
			})
			return
		}
		in.CommentPolicy = &cp
	}

	updated, err := h.Store.UpdateWork(r.Context(), in)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}

	if len(newlyAddedKeys) > 0 || (req.ScrubOriginalExif != nil && *req.ScrubOriginalExif && !existing.ScrubOriginalExif) {
		var keysToProcess map[string]bool
		if req.ScrubOriginalExif == nil || !*req.ScrubOriginalExif || existing.ScrubOriginalExif {
			keysToProcess = newlyAddedKeys
		}
		h.enqueuePageProcessing(r.Context(), principal.AccountID, updated, cfg, keysToProcess)
	}

	authors, tags := h.hydrateAuthorsAndTags(r.Context(), r, []string{updated.AuthorAccountID}, updated.TagIDs)
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, toWorkDTO(updated, authors, tags))
}

func (h Handlers) deleteWork(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	cfg := h.loadConfig(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.feature_disabled")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(principal.AccountID))
	defer release()
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	workID := strings.TrimSpace(r.PathValue("workId"))
	if workID == "" {
		h.writeErr(w, r, http.StatusNotFound, "visualworks.not_found")
		return
	}
	if err := h.Store.DeleteWork(r.Context(), workID, principal.AccountID, false, h.nowMillis()); err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) writeStoreErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "visualworks.not_found")
	case errors.Is(err, api.ErrSeriesNotFound):
		h.writeErr(w, r, http.StatusNotFound, "visualworks.series_not_found")
	case errors.Is(err, api.ErrPageNotFound):
		h.writeErr(w, r, http.StatusNotFound, "visualworks.page_not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "visualworks.forbidden")
	case errors.Is(err, api.ErrDuplicateChapter):
		h.writeErr(w, r, http.StatusConflict, "visualworks.duplicate_chapter")
	case errors.Is(err, api.ErrInvalidState):
		h.writeErr(w, r, http.StatusConflict, "visualworks.invalid_state")
	case errors.Is(err, api.ErrAssetOwnershipMismatch):
		h.writeErr(w, r, http.StatusForbidden, "visualworks.asset_ownership_mismatch")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.service_unavailable")
	}
}
