package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"io"
	"math"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/geoip"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/locales"
	"golang.org/x/sync/errgroup"
)

const (
	maxVideoTags      = 20
	minStoryTTLHours  = 1
	maxStoryTTLHours  = 72
	defaultStoryHours = 24
)

type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	EvaluateCompliance(ctx context.Context, principal *access.Principal, contentRating string, youthApproved bool) (access.ComplianceDecision, error)
	CheckCompliance(w http.ResponseWriter, r *http.Request, principal *access.Principal, contentRating string, youthApproved bool) (access.ComplianceDecision, bool)
}

type ProfileCard = domain.ProfileCard

type ProfileCards interface {
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]ProfileCard, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]ProfileCard, error)
}

type UserPreferences = domain.UserPreferences

type PreferencesReader interface {
	PreferencesByAccountID(ctx context.Context, accountID string) (UserPreferences, bool, error)
}

type InteractionPrivacy = domain.InteractionPrivacy

type InteractionPrivacyReader interface {
	InteractionPrivacy(ctx context.Context, accountID string) (InteractionPrivacy, error)
}

type AccountSummary = domain.AccountSummary

type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]AccountSummary, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]AccountSummary, error)
}

type RuleSet = struct {
	Viewer      string
	Authors     []*string
	Tags        []float64
	Keywords    []string
	Expressions []*string
}

type ContentPolicy interface {
	ForAccount(context.Context, string) (RuleSet, error)
	TextFilter(context.Context, string) (func(string) bool, error)
}

type BlockRelations interface {
	BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error)
}

type Following interface {
	IsFollowing(context.Context, string, string) (bool, error)
}

type WatchRecorder interface {
	RecordWatch(ctx context.Context, accountID string, uid, videoID int64, now time.Time) error
	RecordHistory(ctx context.Context, accountID string, uid, videoID int64, now time.Time) error
	RecordHistoryWithTitle(ctx context.Context, accountID string, uid, videoID int64, title string, now time.Time) error
}

type ViewCounter interface {
	Record(videoUUID, viewerKey string) bool
}

type VoteSummary interface {
	Summary(ctx context.Context, videoUUID, viewerAccountID string) (upvotes, downvotes int64, viewerVote string, err error)
}

type SearchQuery = struct{ Keyword string }
type SearchCandidates = struct{ IDs []int64 }
type CandidateReader interface {
	Enabled() bool
	Candidates(context.Context, SearchQuery) (SearchCandidates, error)
}

type CoverSigner interface {
	VideoCover(context.Context, int64) (string, string, error)
}

type StreamRequest = struct {
	ByteCount *int64
	Metadata  string
}

type StreamReserver interface {
	ReserveFor(context.Context, int64, StreamRequest) (string, error)
}

// WorkDisclosure structurally matches promotions.disclosures@1.0.0 without cross-leaf imports.
type WorkDisclosure = domain.WorkDisclosure

// DisclosureReader structurally matches promotions.disclosures@1.0.0 without cross-leaf imports.
type DisclosureReader interface {
	BatchWorkDisclosures(ctx context.Context, keys []string) (map[string]WorkDisclosure, error)
}

// ResolvedTagCard structurally matches tags.resolve@1.0.0 without cross-leaf imports.
type ResolvedTagCard = domain.ResolvedTagCard

// TagResolver structurally matches tags.resolve@1.0.0 without cross-leaf imports.
type TagResolver interface {
	CanonicalizeIDs(ctx context.Context, ids []int64) ([]int64, error)
	ExpandQueryIDs(ctx context.Context, ids []int64, includeChildren bool) ([]int64, error)
	BatchCardsLocalized(ctx context.Context, ids []int64, locales []string) (map[int64]ResolvedTagCard, error)
}

type Handlers struct {
	Store         api.Store
	Accounts      AccountDirectory
	Profiles      ProfileCards
	Preferences   PreferencesReader
	Privacy       InteractionPrivacyReader
	Blocking      ContentPolicy
	Relations     BlockRelations
	Following     Following
	Entitlements  entitlement.Evaluator
	Disclosures   DisclosureReader
	Tags          TagResolver
	History       WatchRecorder
	Views         ViewCounter
	Votes         VoteSummary
	Search        CandidateReader
	Covers        CoverSigner
	Streams       StreamReserver
	PeerExtractor geoip.PeerExtractor
	GeoIP         geoip.Lookup
	Guard         Guard
	Responder     transport.Responder
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
}

func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodGet, Path: "/api/v1/videos", PATScope: "videos:read", Handle: h.Guard.Optional(h.listVideos)},
		{Method: http.MethodGet, Path: "/api/v1/me/videos", PATScope: "videos:read", Handle: h.Guard.RequireSession(h.listMyVideos)},
		{Method: http.MethodGet, Path: "/api/v1/videos/{videoRef}", PATScope: "videos:read", Handle: h.Guard.Optional(h.getVideo)},
		{Method: http.MethodPost, Path: "/api/v1/videos/{videoRef}/views", Handle: h.Guard.Optional(h.recordView)},
		{Method: http.MethodPost, Path: "/api/v1/videos", PATScope: "videos:write", Handle: h.Guard.RequireActiveSession(h.createDraft)},
		{Method: http.MethodPatch, Path: "/api/v1/videos/{videoUuid}", PATScope: "videos:write", Handle: h.Guard.RequireActiveSession(h.updateVideo)},
		{Method: http.MethodDelete, Path: "/api/v1/videos/{videoUuid}", PATScope: "videos:write", Handle: h.Guard.RequireSession(h.deleteOwned)},
		{Method: http.MethodPost, Path: "/api/v1/videos/upload-sessions", PATScope: "videos:write", Handle: h.Guard.RequireActiveSession(h.createUploadSession)},
		{Method: http.MethodPost, Path: "/api/v1/videos/cover-upload-sessions", PATScope: "videos:write", Handle: h.Guard.RequireActiveSession(h.createCoverSession)},
		{Method: http.MethodGet, Path: "/api/v1/admin/videos", Permission: "admin.videos.moderate", Handle: h.Guard.RequirePermission("admin.videos.moderate", h.adminListVideos)},
		{Method: http.MethodGet, Path: "/api/v1/admin/videos/pending", Permission: "admin.videos.moderate", Handle: h.Guard.RequirePermission("admin.videos.moderate", h.adminListPending)},
		{Method: http.MethodPost, Path: "/api/v1/admin/videos/batch-moderate", Permission: "admin.videos.moderate", Handle: h.Guard.RequirePermission("admin.videos.moderate", h.adminBatchModerate)},
		{Method: http.MethodGet, Path: "/api/v1/admin/videos/{videoRef}", Permission: "admin.videos.moderate", Handle: h.Guard.RequirePermission("admin.videos.moderate", h.adminGetVideo)},
		{Method: http.MethodPatch, Path: "/api/v1/admin/videos/{videoUuid}", Permission: "admin.videos.moderate", Handle: h.Guard.RequirePermission("admin.videos.moderate", h.adminUpdateVideo)},
		{Method: http.MethodPost, Path: "/api/v1/admin/videos/{videoUuid}/approve", Permission: "admin.videos.moderate", Handle: h.Guard.RequirePermission("admin.videos.moderate", h.adminApprove)},
		{Method: http.MethodPost, Path: "/api/v1/admin/videos/{videoUuid}/reject", Permission: "admin.videos.moderate", Handle: h.Guard.RequirePermission("admin.videos.moderate", h.adminReject)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/videos/{videoUuid}", Permission: "admin.videos.moderate", Handle: h.Guard.RequirePermission("admin.videos.moderate", h.adminDelete)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "videos"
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

func filterVideosText(rows []api.Video, match func(string) bool) []api.Video {
	if match == nil || len(rows) == 0 {
		return rows
	}
	kept := make([]api.Video, 0, len(rows))
	for _, row := range rows {
		if match(row.Title) || match(row.Description) {
			continue
		}
		kept = append(kept, row)
	}
	return kept
}

func computeMinUploadedAt(timelineRange string, now time.Time) int64 {
	switch strings.ToLower(strings.TrimSpace(timelineRange)) {
	case "3d":
		return now.UTC().Add(-3 * 24 * time.Hour).UnixMilli()
	case "6m":
		return now.UTC().AddDate(0, -6, 0).UnixMilli()
	default:
		return 0
	}
}

func isOwnerOrCoCreator(v api.Video, viewer *access.Principal) bool {
	if viewer == nil || viewer.AccountID == "" {
		return false
	}
	if viewer.AccountID == v.AuthorAccountID {
		return true
	}
	return slices.Contains(v.AcceptedParticipantAccountIDs, viewer.AccountID)
}

func resolveIPRegion(r *http.Request, peer geoip.PeerExtractor, lookup geoip.Lookup) *api.IPRegion {
	if peer == nil || lookup == nil {
		return nil
	}
	addr, ok := peer.ClientIP(r)
	if !ok {
		return nil
	}
	loc, found, err := lookup.LookupIP(r.Context(), addr, transport.AcceptedLocales(r.Context()))
	if err != nil || !found {
		return nil
	}
	region := loc.DisplayRegion()
	if loc.CountryCode == "" && region == "" {
		return nil
	}
	return &api.IPRegion{CountryCode: loc.CountryCode, RegionName: region}
}

func checkViewerVideoAccess(
	w http.ResponseWriter,
	r *http.Request,
	v api.Video,
	viewer *access.Principal,
	st api.Store,
	following Following,
	entitlements entitlement.Evaluator,
	guard Guard,
	resp transport.Responder,
	clk clock.Source,
) bool {
	if isOwnerOrCoCreator(v, viewer) {
		w.Header().Set("Cache-Control", "no-store")
		return true
	}
	if v.Status != api.StatusPublished {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteError(resp, w, r, locales.Catalog(), http.StatusNotFound, "videos.not_found", nil)
		return false
	}
	now := clock.Now(clk).UnixMilli()
	if v.Format == api.FormatStory && v.ExpiresAt > 0 && v.ExpiresAt <= now {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteError(resp, w, r, locales.Catalog(), http.StatusForbidden, "videos.private_video", nil)
		return false
	}
	switch v.Visibility {
	case "", api.VisibilityPublic, api.VisibilityUnlisted:
	case api.VisibilityPrivate:
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteError(resp, w, r, locales.Catalog(), http.StatusForbidden, "videos.private_video", nil)
		return false
	case api.VisibilityFollowersOnly:
		w.Header().Set("Cache-Control", "no-store")
		if viewer == nil || following == nil {
			transport.WriteError(resp, w, r, locales.Catalog(), http.StatusForbidden, "videos.followers_only", nil)
			return false
		}
		ok, err := following.IsFollowing(r.Context(), viewer.AccountID, v.AuthorAccountID)
		if err != nil || !ok {
			transport.WriteError(resp, w, r, locales.Catalog(), http.StatusForbidden, "videos.followers_only", nil)
			return false
		}
	case api.VisibilityPassword:
		w.Header().Set("Cache-Control", "no-store")
		tok := strings.TrimSpace(r.Header.Get("X-Video-Access-Token"))
		if tok == "" {
			transport.WriteError(resp, w, r, locales.Catalog(), http.StatusForbidden, "videos.password_required", nil)
			return false
		}
		ok, err := st.VerifyUnlockToken(r.Context(), v.VideoUUID, tok)
		if err != nil || !ok {
			transport.WriteError(resp, w, r, locales.Catalog(), http.StatusForbidden, "videos.password_required", nil)
			return false
		}
	case api.VisibilitySponsorsOnly, api.VisibilityVIPOnly, api.VisibilityPaid:
		w.Header().Set("Cache-Control", "no-store")
		if v.IsTrialPreview {
			break
		}
		if entitlements == nil {
			transport.WriteError(resp, w, r, locales.Catalog(), http.StatusForbidden, "videos.entitlement_required", nil)
			return false
		}
		var viewerID string
		if viewer != nil {
			viewerID = viewer.AccountID
		}
		decision, err := entitlements.CheckWorkAccess(r.Context(), entitlement.WorkAccessRequest{
			ViewerAccountID:  viewerID,
			CreatorAccountID: v.AuthorAccountID,
			WorkKind:         "video",
			WorkID:           v.VideoUUID,
			RequiredGate:     v.Visibility,
			RequiredTierID:   v.RequiredTierID,
			IsTrialPreview:   v.IsTrialPreview,
		})
		if err != nil {
			transport.WriteError(resp, w, r, locales.Catalog(), http.StatusServiceUnavailable, "videos.service_unavailable", nil)
			return false
		}
		if !decision.Allowed {
			transport.WriteError(resp, w, r, locales.Catalog(), http.StatusForbidden, "videos.entitlement_required", nil)
			return false
		}
	default:
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteError(resp, w, r, locales.Catalog(), http.StatusForbidden, "videos.private_video", nil)
		return false
	}
	if guard != nil {
		if _, allowed := guard.CheckCompliance(w, r, viewer, v.AgeRating, v.YouthPoolApproved); !allowed {
			return false
		}
	}
	return true
}

func (h Handlers) listVideos(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"uploadedAt", "watchedCount", "relevance"}, "uploadedAt", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_pagination", errs...)
		return
	}
	nowTime := clock.Now(h.Clock)
	q := api.ListQuery{Page: pg.Page, PageSize: pg.PageSize, SortBy: pg.SortBy, SortOrder: pg.SortOrder, Now: nowTime.UnixMilli()}
	if h.Guard != nil {
		decision, allowed := h.Guard.CheckCompliance(w, r, viewer, access.RatingAll, true)
		if !allowed {
			return
		}
		q.YouthOnly = decision.YouthOnly
	}
	if rawAuthor := strings.TrimSpace(r.URL.Query().Get("authorUid")); rawAuthor != "" {
		uid, err := strconv.ParseInt(rawAuthor, 10, 64)
		if err != nil || uid <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
			return
		}
		q.AuthorUID = &uid
		q.AuthorAccountID = h.resolveAccountIDByUID(r.Context(), uid)
		if h.Privacy != nil && q.AuthorAccountID != "" {
			if priv, prErr := h.Privacy.InteractionPrivacy(r.Context(), q.AuthorAccountID); prErr == nil {
				transport.ApplyIndexingHeaders(w.Header(), priv.DisallowSearchIndexing, priv.DisallowAICrawling)
				if viewer == nil || viewer.AccountID != q.AuthorAccountID {
					q.MinUploadedAt = computeMinUploadedAt(priv.TimelineRange, nowTime)
				}
			}
		}
	}
	if part := strings.TrimSpace(r.URL.Query().Get("partition")); part != "" {
		if utf8.RuneCountInString(part) > 64 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
			return
		}
		q.Partition = part
	}
	if subPart := strings.TrimSpace(r.URL.Query().Get("subPartition")); subPart != "" {
		if utf8.RuneCountInString(subPart) > 64 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
			return
		}
		q.SubPartition = subPart
	}
	if cat := strings.TrimSpace(r.URL.Query().Get("category")); cat != "" {
		if utf8.RuneCountInString(cat) > 64 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
			return
		}
		q.Category = cat
	}
	if rawTags := strings.TrimSpace(r.URL.Query().Get("tagIds")); rawTags != "" {
		for _, part := range strings.Split(rawTags, ",") {
			id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
			if err != nil || id <= 0 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
				return
			}
			q.TagIDs = append(q.TagIDs, id)
			if len(q.TagIDs) > maxVideoTags {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
				return
			}
		}
		if h.Tags != nil && len(q.TagIDs) > 0 {
			if expanded, expErr := h.Tags.ExpandQueryIDs(r.Context(), q.TagIDs, true); expErr == nil && len(expanded) > 0 {
				q.TagIDs = expanded
			}
		}
	}
	if kw := strings.TrimSpace(r.URL.Query().Get("query")); kw != "" {
		if utf8.RuneCountInString(kw) > 100 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
			return
		}
		if h.Search == nil || !h.Search.Enabled() {
			h.writeErr(w, r, http.StatusServiceUnavailable, "videos.search_unavailable")
			return
		}
		cands, err := h.Search.Candidates(r.Context(), SearchQuery{Keyword: kw})
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "videos.search_unavailable")
			return
		}
		q.CandidateIDs = cands.IDs
		if q.CandidateIDs == nil {
			q.CandidateIDs = []int64{}
		}
		if strings.TrimSpace(r.URL.Query().Get("sortBy")) == "" {
			q.SortBy = "relevance"
		}
	}
	var textMatch func(string) bool
	if viewer != nil && h.Blocking != nil {
		if rules, err := h.Blocking.ForAccount(r.Context(), viewer.AccountID); err == nil {
			for _, a := range rules.Authors {
				if a != nil && *a != "" {
					q.BlockedAuthors = append(q.BlockedAuthors, *a)
				}
			}
			for _, tid := range rules.Tags {
				if !math.IsNaN(tid) && !math.IsInf(tid, 0) && tid > 0 && tid == math.Trunc(tid) {
					q.BlockedTags = append(q.BlockedTags, int64(tid))
				}
			}
			if h.Tags != nil && len(q.BlockedTags) > 0 {
				if expanded, expErr := h.Tags.ExpandQueryIDs(r.Context(), q.BlockedTags, false); expErr == nil && len(expanded) > 0 {
					q.BlockedTags = expanded
				}
			}
		}
		textMatch, _ = h.Blocking.TextFilter(r.Context(), viewer.AccountID)
	}
	rows, total, err := h.Store.ListPublished(r.Context(), q)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
		return
	}
	filtered := filterVideosText(rows, textMatch)
	hasMore := int64(pg.Page*pg.PageSize) < total
	// Backfill at most 1 extra page when post-query text filtering removes items.
	if textMatch != nil && len(filtered) < pg.PageSize && hasMore {
		nextQ := q
		nextQ.Page = pg.Page + 1
		if extra, _, extraErr := h.Store.ListPublished(r.Context(), nextQ); extraErr == nil {
			for _, row := range extra {
				if textMatch(row.Title) || textMatch(row.Description) {
					continue
				}
				filtered = append(filtered, row)
				if len(filtered) >= pg.PageSize {
					break
				}
			}
		}
	}
	out := hydrateVideoList(r.Context(), filtered, h.Profiles, h.Disclosures)
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: hasMore,
	}})
}

func (h Handlers) listMyVideos(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_pagination", errs...)
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status == "" {
		status = "all"
	}
	switch status {
	case "all", api.StatusDraft, api.StatusPending, api.StatusRejected, api.StatusScheduled, api.StatusPublished:
	default:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}
	rows, total, err := h.Store.ListByAuthor(r.Context(), p.AccountID, status, pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
		return
	}
	out := hydrateVideoList(r.Context(), rows, h.Profiles, h.Disclosures)
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}

func hydrateVideoList(ctx context.Context, rows []api.Video, profiles ProfileCards, disclosures DisclosureReader) []VideoData {
	seen := make(map[string]struct{}, len(rows))
	authorIDs := make([]string, 0, len(rows))
	seenKeys := make(map[string]struct{}, len(rows))
	disclosureKeys := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.VideoUUID != "" {
			key := "video:" + r.VideoUUID
			if _, ok := seenKeys[key]; !ok {
				seenKeys[key] = struct{}{}
				disclosureKeys = append(disclosureKeys, key)
			}
		}
		if r.AuthorAccountID != "" {
			if _, ok := seen[r.AuthorAccountID]; !ok {
				seen[r.AuthorAccountID] = struct{}{}
				authorIDs = append(authorIDs, r.AuthorAccountID)
			}
		}
		for _, c := range r.Collaborators {
			if c.AccountID != "" {
				if _, ok := seen[c.AccountID]; !ok {
					seen[c.AccountID] = struct{}{}
					authorIDs = append(authorIDs, c.AccountID)
				}
			}
		}
	}
	var (
		cards           map[string]ProfileCard
		dealDisclosures map[string]WorkDisclosure
	)
	if profiles != nil && len(authorIDs) > 0 && disclosures != nil && len(disclosureKeys) > 0 {
		g, gCtx := errgroup.WithContext(ctx)
		g.Go(func() error {
			if c, err := profiles.BatchByAccountIDs(gCtx, authorIDs); err == nil {
				cards = c
			}
			return nil
		})
		g.Go(func() error {
			if d, err := disclosures.BatchWorkDisclosures(gCtx, disclosureKeys); err == nil {
				dealDisclosures = d
			}
			return nil
		})
		_ = g.Wait()
	} else {
		if profiles != nil && len(authorIDs) > 0 {
			if c, err := profiles.BatchByAccountIDs(ctx, authorIDs); err == nil {
				cards = c
			}
		}
		if disclosures != nil && len(disclosureKeys) > 0 {
			if d, err := disclosures.BatchWorkDisclosures(ctx, disclosureKeys); err == nil {
				dealDisclosures = d
			}
		}
	}
	out := make([]VideoData, 0, len(rows))
	for _, row := range rows {
		var pc *ProfileCard
		if c, ok := cards[row.AuthorAccountID]; ok {
			copyC := c
			pc = &copyC
		}
		dto := toVideoData(row, pc)
		if row.VideoUUID != "" {
			if deal, ok := dealDisclosures["video:"+row.VideoUUID]; ok {
				copyDeal := deal
				dto.CommercialDisclosure = buildCommercialDisclosure(row, &copyDeal)
			}
		}
		for i, c := range row.Collaborators {
			if cc, ok := cards[c.AccountID]; ok && i < len(dto.Collaborators) {
				dto.Collaborators[i].Username = cc.Username
				dto.Collaborators[i].Nickname = cc.Nickname
				dto.Collaborators[i].Avatar = cc.Avatar
			}
		}
		out = append(out, dto)
	}
	return out
}

// getVideo is a pure read endpoint with zero watch/history write side effects.
// Published videos hit the bounded L1 cache; unpublished drafts/scheduled videos
// fall back to a direct Primary check accessible only to the author or accepted co-creators.
func (h Handlers) getVideo(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	if ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_ref")
		return
	}
	v, err := h.Store.GetByRef(r.Context(), ref, false)
	if errors.Is(err, api.ErrNotFound) && viewer != nil {
		draft, draftErr := h.Store.GetByRef(r.Context(), ref, true)
		if draftErr == nil && isOwnerOrCoCreator(draft, viewer) {
			w.Header().Set("Cache-Control", "no-store")
			v, err = draft, nil
		}
	}
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "videos.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
		return
	}
	if !checkViewerVideoAccess(w, r, v, viewer, h.Store, h.Following, h.Entitlements, h.Guard, h.Responder, h.Clock) {
		return
	}
	disallowSearch := v.Visibility == api.VisibilityUnlisted ||
		v.Visibility == api.VisibilityPrivate ||
		v.Visibility == api.VisibilityPassword ||
		v.Visibility == api.VisibilityFollowersOnly ||
		v.Visibility == api.VisibilitySponsorsOnly ||
		v.Visibility == api.VisibilityVIPOnly ||
		v.Visibility == api.VisibilityPaid
	disallowAI := false
	var viewerID string
	if viewer != nil {
		viewerID = viewer.AccountID
	}

	var (
		privSearch  bool
		privAI      bool
		hydrated    []VideoData
		voteSummary *VoteSummaryData
		isFollowing bool
		isBlocked   bool
	)
	g, gCtx := errgroup.WithContext(r.Context())
	if h.Privacy != nil && v.AuthorAccountID != "" {
		g.Go(func() error {
			if priv, pErr := h.Privacy.InteractionPrivacy(gCtx, v.AuthorAccountID); pErr == nil {
				privSearch = priv.DisallowSearchIndexing
				privAI = priv.DisallowAICrawling
			}
			return nil
		})
	}
	g.Go(func() error {
		hydrated = hydrateVideoList(gCtx, []api.Video{v}, h.Profiles, h.Disclosures)
		return nil
	})
	if h.Votes != nil && v.Status == api.StatusPublished {
		g.Go(func() error {
			if up, down, vVote, e := h.Votes.Summary(gCtx, v.VideoUUID, viewerID); e == nil {
				voteSummary = &VoteSummaryData{Upvotes: up, Downvotes: down, ViewerVote: vVote}
			}
			return nil
		})
	}
	if viewerID != "" && v.AuthorAccountID != "" && viewerID != v.AuthorAccountID {
		if h.Following != nil {
			g.Go(func() error {
				if ok, e := h.Following.IsFollowing(gCtx, viewerID, v.AuthorAccountID); e == nil {
					isFollowing = ok
				}
				return nil
			})
		}
		if h.Relations != nil {
			g.Go(func() error {
				if blocked, byOther, _, e := h.Relations.BlockRelations(gCtx, viewerID, v.AuthorAccountID, v.AuthorUID); e == nil {
					isBlocked = blocked || byOther
				}
				return nil
			})
		}
	}
	_ = g.Wait()

	disallowSearch = disallowSearch || privSearch
	disallowAI = privAI
	transport.ApplyIndexingHeaders(w.Header(), disallowSearch, disallowAI)

	dto := hydrated[0]
	dto.Votes = voteSummary
	dto.IsFollowing = isFollowing
	dto.IsBlocked = isBlocked
	h.Responder.OK(w, r, dto)
}

func (h Handlers) resolveAccountIDByUID(ctx context.Context, uid int64) string {
	if h.Accounts != nil {
		if acc, ok, err := h.Accounts.ByUID(ctx, uid); err == nil && ok && acc.AccountID != "" {
			return acc.AccountID
		}
	}
	if resolver, ok := h.Store.(interface {
		ResolveAccountIDByUID(context.Context, int64) string
	}); ok {
		if id := resolver.ResolveAccountIDByUID(ctx, uid); id != "" {
			return id
		}
	}
	if h.Profiles != nil {
		if cards, err := h.Profiles.BatchByUIDs(ctx, []int64{uid}); err == nil {
			if card, ok := cards[uid]; ok && card.AccountID != "" {
				return card.AccountID
			}
		}
	}
	return ""
}

func (h Handlers) anonymousViewerKey(r *http.Request) string {
	var host string
	if h.PeerExtractor != nil {
		if addr, ok := h.PeerExtractor.ClientIP(r); ok && addr.IsValid() {
			host = addr.Unmap().String()
		}
	}
	if host == "" {
		host = strings.TrimSpace(r.RemoteAddr)
		if splitHost, _, err := net.SplitHostPort(host); err == nil {
			host = splitHost
		}
	}
	ua := strings.TrimSpace(r.UserAgent())
	if len(ua) > 96 {
		ua = ua[:96]
	}
	sum := sha256.Sum256([]byte(host + "\x00" + ua))
	return "anon:" + hex.EncodeToString(sum[:12])
}

// recordView explicitly records a deduplicated async view count increment (both
// authenticated and anonymous) and updates browsing history for logged-in viewers
// unless NoViewHistory is enabled in their preferences.
func (h Handlers) recordView(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	if ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_ref")
		return
	}
	var subject admission.Subject
	if viewer != nil {
		subject = admission.VerifiedUUID(viewer.AccountID)
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, subject)
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "videos.rate_limited", nil)
		return
	}
	defer release()

	v, err := h.Store.GetByRef(r.Context(), ref, false)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "videos.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
		return
	}
	if v.Status != api.StatusPublished || v.VideoID <= 0 {
		h.writeErr(w, r, http.StatusNotFound, "videos.not_found")
		return
	}
	if !checkViewerVideoAccess(w, r, v, viewer, h.Store, h.Following, h.Entitlements, h.Guard, h.Responder, h.Clock) {
		return
	}

	skipCount := false
	if viewer != nil && h.Relations != nil && v.AuthorAccountID != "" && v.AuthorAccountID != viewer.AccountID {
		if _, byOther, _, bErr := h.Relations.BlockRelations(r.Context(), viewer.AccountID, v.AuthorAccountID, v.AuthorUID); bErr == nil && byOther {
			skipCount = true
		}
	}
	if !skipCount && h.Views != nil {
		viewerKey := h.anonymousViewerKey(r)
		if viewer != nil {
			viewerKey = "acct:" + viewer.AccountID
		}
		h.Views.Record(v.VideoUUID, viewerKey)
	}
	if viewer != nil && h.History != nil {
		skipHistory := false
		if h.Preferences != nil {
			if prefs, ok, pErr := h.Preferences.PreferencesByAccountID(r.Context(), viewer.AccountID); pErr == nil && ok && prefs.NoViewHistory {
				skipHistory = true
			}
		}
		if !skipHistory {
			now := clock.Now(h.Clock)
			_ = h.History.RecordWatch(r.Context(), viewer.AccountID, viewer.UID, v.VideoID, now)
			_ = h.History.RecordHistoryWithTitle(r.Context(), viewer.AccountID, viewer.UID, v.VideoID, v.Title, now)
		}
	}
	h.Responder.NoContent(w, r)
}

func validateParts(raw []VideoPartDTO, allowEmpty bool) ([]api.VideoPart, bool) {
	if len(raw) == 0 {
		if allowEmpty {
			return []api.VideoPart{}, true
		}
		return nil, false
	}
	if len(raw) > 100 {
		return nil, false
	}
	parts := make([]api.VideoPart, 0, len(raw))
	for i, part := range raw {
		pt := strings.TrimSpace(part.Title)
		pl := strings.TrimSpace(part.Link)
		if pt == "" || pl == "" || utf8.RuneCountInString(pt) > 120 {
			return nil, false
		}
		if math.IsNaN(part.Duration) || math.IsInf(part.Duration, 0) || part.Duration < 0 {
			return nil, false
		}
		var chs []api.Chapter
		for _, ch := range part.Chapters {
			chs = append(chs, api.Chapter{Title: ch.Title, StartSeconds: ch.StartSeconds, EndSeconds: ch.EndSeconds})
		}
		var seg *api.PartSegments
		if part.Segments != nil {
			seg = &api.PartSegments{
				IntroStartSeconds: part.Segments.IntroStartSeconds,
				IntroEndSeconds:   part.Segments.IntroEndSeconds,
				OutroStartSeconds: part.Segments.OutroStartSeconds,
				OutroEndSeconds:   part.Segments.OutroEndSeconds,
			}
		}
		parts = append(parts, api.VideoPart{
			PartID:   i + 1,
			Title:    pt,
			Link:     pl,
			Duration: part.Duration,
			Chapters: chs,
			Segments: seg,
		})
	}
	return parts, true
}

func validateTagIDs(raw []int64) ([]int64, bool) {
	if len(raw) > maxVideoTags {
		return nil, false
	}
	seen := make(map[int64]struct{}, len(raw))
	out := make([]int64, 0, len(raw))
	for _, id := range raw {
		if id <= 0 {
			return nil, false
		}
		if _, dup := seen[id]; !dup {
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	return out, true
}

func (h Handlers) createDraft(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in CreateVideoRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	title := strings.TrimSpace(in.Title)
	desc := strings.TrimSpace(in.Description)
	if title == "" || utf8.RuneCountInString(title) > 120 || utf8.RuneCountInString(desc) > 5000 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}
	if math.IsNaN(in.Duration) || math.IsInf(in.Duration, 0) || in.Duration < 0 || (!in.SaveAsDraft && in.Duration <= 0) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}
	parts, ok := validateParts(in.Parts, in.SaveAsDraft)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}
	tagIDs, ok := validateTagIDs(in.TagIDs)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}
	if h.Tags != nil && len(tagIDs) > 0 {
		if canon, cErr := h.Tags.CanonicalizeIDs(r.Context(), tagIDs); cErr == nil {
			tagIDs = canon
		}
	}
	vis := api.NormalizeVisibility(in.Visibility)
	if vis == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}
	requiredTierID := strings.TrimSpace(in.RequiredTierID)
	disclosureLabel := strings.TrimSpace(in.DisclosureLabel)
	if utf8.RuneCountInString(requiredTierID) > 64 || utf8.RuneCountInString(disclosureLabel) > 64 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}
	if vis == api.VisibilityPassword && !in.SaveAsDraft && (len(in.Password) < 4 || len(in.Password) > 128) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}
	if in.Password != "" && (len(in.Password) < 4 || len(in.Password) > 128) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}
	ageRating := api.NormalizeAgeRating(in.AgeRating)
	if ageRating == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}
	format := api.NormalizeFormat(in.Format)
	if format == "" || in.AspectWidth < 0 || in.AspectHeight < 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}
	var cp *api.CommentPolicy
	if in.CommentPolicy != nil {
		normCP, cpOK := api.NormalizeCommentPolicy(&api.CommentPolicy{
			Mode:          in.CommentPolicy.Mode,
			MinFollowDays: in.CommentPolicy.MinFollowDays,
		})
		if !cpOK {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
			return
		}
		cp = &normCP
	}
	nowTime := clock.Now(h.Clock)
	nowMs := nowTime.UnixMilli()

	var scheduledAt int64
	if rawSched := strings.TrimSpace(in.ScheduledPublishAt); rawSched != "" {
		parsed, pErr := time.Parse(time.RFC3339, rawSched)
		if pErr != nil || !parsed.After(nowTime) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
			return
		}
		scheduledAt = parsed.UnixMilli()
	}

	var expiresAt int64
	if format == api.FormatStory {
		if rawExp := strings.TrimSpace(in.ExpiresAt); rawExp != "" {
			parsed, pErr := time.Parse(time.RFC3339, rawExp)
			if pErr != nil {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
				return
			}
			dur := parsed.Sub(nowTime)
			if dur < time.Hour || dur > maxStoryTTLHours*time.Hour {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
				return
			}
			expiresAt = parsed.UnixMilli()
		} else {
			ttlHours := in.StoryTTLHours
			if ttlHours == 0 {
				ttlHours = defaultStoryHours
			}
			if ttlHours < minStoryTTLHours || ttlHours > maxStoryTTLHours {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
				return
			}
			expiresAt = nowTime.Add(time.Duration(ttlHours) * time.Hour).UnixMilli()
		}
	}

	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "videos.rate_limited", nil)
		return
	}
	defer release()

	category := strings.TrimSpace(in.Category)
	partition := strings.TrimSpace(in.Partition)
	subPartition := strings.TrimSpace(in.SubPartition)
	if utf8.RuneCountInString(category) > 64 || utf8.RuneCountInString(partition) > 64 || utf8.RuneCountInString(subPartition) > 64 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}
	if partition == "" {
		partition = category
	}
	saved, err := h.Store.CreateDraft(r.Context(), api.CreateDraftInput{
		AuthorAccountID:             p.AccountID,
		AuthorUID:                   p.UID,
		SaveAsDraft:                 in.SaveAsDraft,
		ScheduledPublishAt:          scheduledAt,
		Visibility:                  vis,
		RequiredTierID:              requiredTierID,
		IsTrialPreview:              in.IsTrialPreview,
		ContainsCommercialPromotion: in.ContainsCommercialPromotion,
		DisclosureLabel:             disclosureLabel,
		Password:                    in.Password,
		AgeRating:                   ageRating,
		YouthPoolApproved:           in.YouthPoolApproved,
		CommentPolicy:               cp,
		IPRegion:                    resolveIPRegion(r, h.PeerExtractor, h.GeoIP),
		Format:                      format,
		AspectWidth:                 in.AspectWidth,
		AspectHeight:                in.AspectHeight,
		ExpiresAt:                   expiresAt,
		Title:                       title,
		Description:                 desc,
		Cover:                       strings.TrimSpace(in.Cover),
		Category:                    category,
		Partition:                   partition,
		SubPartition:                subPartition,
		Copyright:                   strings.TrimSpace(in.Copyright),
		OriginalAuthor:              strings.TrimSpace(in.OriginalAuthor),
		OriginalLink:                strings.TrimSpace(in.OriginalLink),
		Duration:                    in.Duration,
		TagIDs:                      tagIDs,
		Parts:                       parts,
		Now:                         nowMs,
	})
	if errors.Is(err, api.ErrInvalidInput) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
		return
	}
	h.Responder.Created(w, r, toVideoData(saved, nil))
}

func (h Handlers) updateVideo(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	vidUUID := strings.TrimSpace(r.PathValue("videoUuid"))
	if vidUUID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_ref")
		return
	}
	var in UpdateVideoRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	patch := api.UpdateVideoInput{
		VideoUUID:      vidUUID,
		ActorAccountID: p.AccountID,
		Now:            clock.Now(h.Clock).UnixMilli(),
	}
	if in.Title.Set {
		if in.Title.Null {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
			return
		}
		t := strings.TrimSpace(in.Title.Value)
		if t == "" || utf8.RuneCountInString(t) > 120 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
			return
		}
		patch.Title = &t
	}
	if in.Description.Set {
		v := ""
		if !in.Description.Null {
			v = strings.TrimSpace(in.Description.Value)
			if utf8.RuneCountInString(v) > 5000 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
				return
			}
		}
		patch.Description = &v
	}
	if in.Cover.Set {
		v := ""
		if !in.Cover.Null {
			v = strings.TrimSpace(in.Cover.Value)
			if utf8.RuneCountInString(v) > 256 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
				return
			}
		}
		patch.Cover = &v
	}
	if in.Category.Set {
		v := ""
		if !in.Category.Null {
			v = strings.TrimSpace(in.Category.Value)
			if utf8.RuneCountInString(v) > 64 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
				return
			}
		}
		patch.Category = &v
	}
	if in.Partition.Set {
		v := ""
		if !in.Partition.Null {
			v = strings.TrimSpace(in.Partition.Value)
			if utf8.RuneCountInString(v) > 64 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
				return
			}
		}
		patch.Partition = &v
	}
	if in.SubPartition.Set {
		v := ""
		if !in.SubPartition.Null {
			v = strings.TrimSpace(in.SubPartition.Value)
			if utf8.RuneCountInString(v) > 64 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
				return
			}
		}
		patch.SubPartition = &v
	}
	if in.Copyright.Set {
		v := ""
		if !in.Copyright.Null {
			v = strings.TrimSpace(in.Copyright.Value)
			if utf8.RuneCountInString(v) > 64 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
				return
			}
		}
		patch.Copyright = &v
	}
	if in.OriginalAuthor.Set {
		v := ""
		if !in.OriginalAuthor.Null {
			v = strings.TrimSpace(in.OriginalAuthor.Value)
			if utf8.RuneCountInString(v) > 120 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
				return
			}
		}
		patch.OriginalAuthor = &v
	}
	if in.OriginalLink.Set {
		v := ""
		if !in.OriginalLink.Null {
			v = strings.TrimSpace(in.OriginalLink.Value)
			if utf8.RuneCountInString(v) > 512 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
				return
			}
		}
		patch.OriginalLink = &v
	}
	if in.Duration.Set {
		if in.Duration.Null || math.IsNaN(in.Duration.Value) || math.IsInf(in.Duration.Value, 0) || in.Duration.Value <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
			return
		}
		d := in.Duration.Value
		patch.Duration = &d
	}
	if in.TagIDs.Set {
		var tags []int64
		if !in.TagIDs.Null {
			var ok bool
			tags, ok = validateTagIDs(in.TagIDs.Value)
			if !ok {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
				return
			}
			if h.Tags != nil && len(tags) > 0 {
				if canon, cErr := h.Tags.CanonicalizeIDs(r.Context(), tags); cErr == nil {
					tags = canon
				}
			}
		}
		patch.TagIDs = &tags
	}
	if in.Parts.Set {
		if in.Parts.Null {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
			return
		}
		parts, ok := validateParts(in.Parts.Value, false)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
			return
		}
		patch.Parts = &parts
	}
	if in.Visibility.Set {
		if in.Visibility.Null {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
			return
		}
		vis := api.NormalizeVisibility(in.Visibility.Value)
		if vis == "" {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
			return
		}
		patch.Visibility = &vis
	}
	if in.RequiredTierID.Set {
		v := ""
		if !in.RequiredTierID.Null {
			v = strings.TrimSpace(in.RequiredTierID.Value)
			if utf8.RuneCountInString(v) > 64 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
				return
			}
		}
		patch.RequiredTierID = &v
	}
	if in.IsTrialPreview.Set && !in.IsTrialPreview.Null {
		v := in.IsTrialPreview.Value
		patch.IsTrialPreview = &v
	}
	if in.ContainsCommercialPromotion.Set && !in.ContainsCommercialPromotion.Null {
		v := in.ContainsCommercialPromotion.Value
		patch.ContainsCommercialPromotion = &v
	}
	if in.DisclosureLabel.Set {
		v := ""
		if !in.DisclosureLabel.Null {
			v = strings.TrimSpace(in.DisclosureLabel.Value)
			if utf8.RuneCountInString(v) > 64 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
				return
			}
		}
		patch.DisclosureLabel = &v
	}
	if in.Password.Set && !in.Password.Null {
		pw := in.Password.Value
		if len(pw) < 4 || len(pw) > 128 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
			return
		}
		patch.Password = &pw
	}
	if in.AgeRating.Set {
		if in.AgeRating.Null {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
			return
		}
		rVal := api.NormalizeAgeRating(in.AgeRating.Value)
		if rVal == "" {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
			return
		}
		patch.AgeRating = &rVal
	}
	if in.YouthPoolApproved.Set && !in.YouthPoolApproved.Null {
		v := in.YouthPoolApproved.Value
		patch.YouthPoolApproved = &v
	}
	if in.CommentPolicy.Set && !in.CommentPolicy.Null {
		cp, cpOK := api.NormalizeCommentPolicy(&api.CommentPolicy{
			Mode:          in.CommentPolicy.Value.Mode,
			MinFollowDays: in.CommentPolicy.Value.MinFollowDays,
		})
		if !cpOK {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
			return
		}
		patch.CommentPolicy = &cp
	}
	if in.Format.Set {
		if in.Format.Null {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
			return
		}
		f := api.NormalizeFormat(in.Format.Value)
		if f == "" {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
			return
		}
		patch.Format = &f
	}
	if in.AspectWidth.Set && !in.AspectWidth.Null {
		if in.AspectWidth.Value < 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
			return
		}
		v := in.AspectWidth.Value
		patch.AspectWidth = &v
	}
	if in.AspectHeight.Set && !in.AspectHeight.Null {
		if in.AspectHeight.Value < 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
			return
		}
		v := in.AspectHeight.Value
		patch.AspectHeight = &v
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "videos.rate_limited", nil)
		return
	}
	defer release()
	updated, err := h.Store.UpdateVideo(r.Context(), patch)
	switch {
	case err == nil:
		h.Responder.OK(w, r, hydrateVideoList(r.Context(), []api.Video{updated}, nil, h.Disclosures)[0])
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "videos.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "videos.forbidden")
	case errors.Is(err, api.ErrInvalidInput):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
	}
}

func (h Handlers) deleteOwned(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	vidUUID := strings.TrimSpace(r.PathValue("videoUuid"))
	if vidUUID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_ref")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "videos.rate_limited", nil)
		return
	}
	defer release()
	_, err := h.Store.DeleteByUUID(r.Context(), vidUUID, p.AccountID, false, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "videos.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "videos.forbidden")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
	}
}

func (h Handlers) createUploadSession(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Streams == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.upload_unavailable")
		return
	}
	var in CreateUploadSessionRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if in.FileSizeBytes <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}
	release, originOK, allowed, retryAfter := admission.BeginSigningWithRetry(r.Context(), h.Admission, admission.VerifiedUUID(p.AccountID))
	if !originOK {
		h.writeErr(w, r, http.StatusForbidden, "videos.origin_denied")
		return
	}
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "videos.rate_limited", nil)
		return
	}
	defer release()
	size := in.FileSizeBytes
	dest, err := h.Streams.ReserveFor(r.Context(), p.UID, StreamRequest{ByteCount: &size, Metadata: in.Metadata})
	if err != nil || dest == "" {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.upload_unavailable")
		return
	}
	w.Header().Set("Location", dest)
	expires := clock.Now(h.Clock).UTC().Add(3600 * time.Second).Format(time.RFC3339)
	h.Responder.Created(w, r, UploadGrantData{UploadURL: dest, ExpiresAt: expires})
}

func (h Handlers) createCoverSession(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Covers == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.upload_unavailable")
		return
	}
	release, originOK, allowed, retryAfter := admission.BeginSigningWithRetry(r.Context(), h.Admission, admission.VerifiedUUID(p.AccountID))
	if !originOK {
		h.writeErr(w, r, http.StatusForbidden, "videos.origin_denied")
		return
	}
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "videos.rate_limited", nil)
		return
	}
	defer release()
	url, key, err := h.Covers.VideoCover(r.Context(), p.UID)
	if err != nil || url == "" || key == "" {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.upload_unavailable")
		return
	}
	expires := clock.Now(h.Clock).UTC().Add(660 * time.Second).Format(time.RFC3339)
	h.Responder.Created(w, r, UploadGrantData{UploadURL: url, AssetKey: key, ExpiresAt: expires})
}

func (h Handlers) adminListPending(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_pagination", errs...)
		return
	}
	rows, total, err := h.Store.ListPending(r.Context(), pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
		return
	}
	out := hydrateVideoList(r.Context(), rows, h.Profiles, h.Disclosures)
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) adminApprove(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	vidUUID := strings.TrimSpace(r.PathValue("videoUuid"))
	if vidUUID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_ref")
		return
	}
	var in ApproveVideoRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !h.Responder.Decode(w, r, &in) {
			return
		}
	} else if r.Body != nil {
		_, _ = io.Copy(io.Discard, r.Body) // Drain optional empty request body for HTTP keep-alive reuse.
	}
	saved, err := h.Store.ApproveDraft(r.Context(), api.ApproveInput{
		VideoUUID:     vidUUID,
		AssignVideoID: in.AssignVideoID,
		EditorID:      p.AccountID,
		Now:           clock.Now(h.Clock).UnixMilli(),
	})
	event := audit.Event{Action: audit.Define("videos.admin.approve"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("video", vidUUID), Outcome: audit.Succeeded}
	switch {
	case err == nil:
		audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, toVideoData(saved, nil))
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "videos.not_found")
	case errors.Is(err, api.ErrAlreadyPublished):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "videos.already_published")
	case errors.Is(err, api.ErrInvalidState):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "videos.invalid_state")
	case errors.Is(err, api.ErrVideoIDTaken):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "videos.video_id_taken")
	case errors.Is(err, api.ErrInvalidVideoID):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_video_id")
	default:
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
	}
}

func (h Handlers) adminReject(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	vidUUID := strings.TrimSpace(r.PathValue("videoUuid"))
	if vidUUID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_ref")
		return
	}
	var in RejectVideoRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !h.Responder.Decode(w, r, &in) {
			return
		}
	} else if r.Body != nil {
		_, _ = io.Copy(io.Discard, r.Body) // Drain optional empty request body for HTTP keep-alive reuse.
	}
	reason := strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(reason) > 500 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}
	saved, err := h.Store.RejectDraft(r.Context(), api.RejectInput{
		VideoUUID: vidUUID,
		Reason:    reason,
		EditorID:  p.AccountID,
		Now:       clock.Now(h.Clock).UnixMilli(),
	})
	event := audit.Event{Action: audit.Define("videos.admin.reject"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("video", vidUUID), Outcome: audit.Succeeded}
	switch {
	case err == nil:
		audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, toVideoData(saved, nil))
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "videos.not_found")
	case errors.Is(err, api.ErrAlreadyPublished):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "videos.already_published")
	case errors.Is(err, api.ErrInvalidState):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "videos.invalid_state")
	default:
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
	}
}

func (h Handlers) adminDelete(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	vidUUID := strings.TrimSpace(r.PathValue("videoUuid"))
	if vidUUID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_ref")
		return
	}
	_, err := h.Store.DeleteByUUID(r.Context(), vidUUID, p.AccountID, true, clock.Now(h.Clock).UnixMilli())
	event := audit.Event{Action: audit.Define("videos.admin.delete"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("video", vidUUID), Outcome: audit.Succeeded}
	if errors.Is(err, api.ErrNotFound) {
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "videos.not_found")
		return
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
		return
	}
	audit.Emit(r.Context(), h.Audit, event)
	h.Responder.NoContent(w, r)
}
