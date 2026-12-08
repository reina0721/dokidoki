package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/internal/hashtag"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/internal/locales"
)

const (
	permTopicsManage = "admin.topics.manage"

	maxSummaryRunes     = 500
	maxCategoryRunes    = 40
	maxSearchQueryRunes = 100
	maxTitleRunes       = 160
	maxEventSummaryRune = 2000
	maxStageTagRunes    = 32
	maxSourceURLRunes   = 1024
	maxWorkIDLen        = 128
	maxPatchBodyBytes   = 1 << 20
	defaultImageMaxByte = 10 * 1024 * 1024
	hardImageMaxByte    = 20 * 1024 * 1024
)

// Guard structurally matches sessionguard.decisions@1.
type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	CheckCompliance(w http.ResponseWriter, r *http.Request, principal *access.Principal, contentRating string, youthApproved bool) (access.ComplianceDecision, bool)
}

// AccountSummary structurally matches accounts.directory@1.
type AccountSummary = struct {
	AccountID string
	UID       int64
	Email     string
	Roles     []string
	CreatedAt int64
}

// AccountDirectory structurally matches accounts.directory@1.
type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]AccountSummary, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]AccountSummary, error)
}

// ProfileCard structurally matches profiles.cards@1.
type ProfileCard = struct {
	AccountID string
	UID       int64
	Username  string
	Nickname  string
	Avatar    string
	Signature string
	Gender    string
}

// ProfileCards structurally matches profiles.cards@1.
type ProfileCards interface {
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]ProfileCard, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]ProfileCard, error)
}

// DirectUploadGrant structurally matches assets.purpose-upload@1.
type DirectUploadGrant = struct {
	AssetKey  string
	UploadURL string
	Method    string
	Headers   map[string]string
	ExpiresAt int64
}

// PurposeUploadSigner structurally matches assets.purpose-upload@1.
type PurposeUploadSigner interface {
	SignDirectUpload(ctx context.Context, owner, purpose, contentType string, maxBytes int64) (DirectUploadGrant, error)
}

// WorkLookup structurally matches space.work-lookup@1.
type WorkLookup interface {
	ResolveWork(ctx context.Context, viewerAccountID, kind, id string) (content.WorkSummary, bool, error)
}

// BlockRuleSet structurally matches blocking.content-policy@1.
type BlockRuleSet = struct {
	Viewer      string
	Authors     []*string
	Tags        []float64
	Keywords    []string
	Expressions []*string
}

// ContentPolicy structurally matches blocking.content-policy@1.
type ContentPolicy interface {
	ForAccount(context.Context, string) (BlockRuleSet, error)
	TextFilter(context.Context, string) (func(string) bool, error)
}

// Handlers binds all HTTP routes owned by domains.topics.
type Handlers struct {
	Store         api.Store
	Guard         Guard
	Responder     transport.Responder
	RuntimeCfg    runtimecfg.Reader
	HotCache      hotcache.Factory
	ContentFilter contentfilter.Checker
	ContentPolicy ContentPolicy
	Works         WorkLookup
	Accounts      AccountDirectory
	Profiles      ProfileCards
	PurposeUpload PurposeUploadSigner
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source

	trendingCache hotcache.Namespace
}

// Register initializes the bounded L1 trending cache and contributes all 14 HTTP routes owned by domains.topics.
func (h Handlers) Register(routes transport.Routes) error {
	if h.HotCache != nil {
		if ns, err := h.HotCache.Namespace(hotcache.Spec{
			Name:       "topics-trending",
			MaxEntries: 128,
			DefaultTTL: 60 * time.Second,
		}); err == nil {
			h.trendingCache = ns
		}
	}

	for _, rt := range []transport.Route{
		// Static topic routes
		{Method: http.MethodPost, Path: "/api/v1/topics/cover-upload-sessions", Handle: h.Guard.RequireActiveSession(h.createCoverUploadSession)},
		{Method: http.MethodGet, Path: "/api/v1/topics/trending", Handle: h.Guard.Optional(h.listTrendingTopics)},

		// Topic entity create/ensure, browse, profile & host/admin curation
		{Method: http.MethodPost, Path: "/api/v1/topics", Handle: h.Guard.RequireActiveSession(h.createOrEnsureTopic)},
		{Method: http.MethodGet, Path: "/api/v1/topics", Handle: h.Guard.Optional(h.listTopics)},
		{Method: http.MethodGet, Path: "/api/v1/topics/{topicRef}", Handle: h.Guard.Optional(h.getTopic)},
		{Method: http.MethodPatch, Path: "/api/v1/topics/{topicRef}", Handle: h.Guard.RequireActiveSession(h.updateTopic)},

		// Event progress timeline curation
		{Method: http.MethodGet, Path: "/api/v1/topics/{topicRef}/timeline", Handle: h.Guard.Optional(h.listTimeline)},
		{Method: http.MethodPost, Path: "/api/v1/topics/{topicRef}/timeline", Handle: h.Guard.RequireActiveSession(h.createTimelineEvent)},
		{Method: http.MethodPatch, Path: "/api/v1/topics/{topicRef}/timeline/{eventId}", Handle: h.Guard.RequireActiveSession(h.updateTimelineEvent)},
		{Method: http.MethodDelete, Path: "/api/v1/topics/{topicRef}/timeline/{eventId}", Handle: h.Guard.RequireActiveSession(h.deleteTimelineEvent)},

		// Topic hot aggregated feed & work attachment
		{Method: http.MethodPost, Path: "/api/v1/topics/{topicRef}/works", Handle: h.Guard.RequireActiveSession(h.attachWork)},
		{Method: http.MethodGet, Path: "/api/v1/topics/{topicRef}/works", Handle: h.Guard.Optional(h.listTopicWorks)},

		// Admin host assignment & revocation
		{Method: http.MethodPut, Path: "/api/v1/admin/topics/{topicRef}/hosts/{uid}", Permission: permTopicsManage, Handle: h.Guard.RequirePermission(permTopicsManage, h.adminAssignHost)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/topics/{topicRef}/hosts/{uid}", Permission: permTopicsManage, Handle: h.Guard.RequirePermission(permTopicsManage, h.adminRevokeHost)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "topics"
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
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "topics.rate_limited", nil)
}

func (h Handlers) settings(ctx context.Context) config.Settings {
	return config.Load(ctx, h.RuntimeCfg)
}

func (h Handlers) nowMillis() int64 {
	return clock.Now(h.Clock).UTC().UnixMilli()
}

func (h Handlers) purgeTrendingCache() {
	if h.trendingCache != nil {
		h.trendingCache.Purge()
	}
}

func (h Handlers) filterText(ctx context.Context, text string) (string, contentfilter.Action) {
	dec := contentfilter.Check(ctx, h.ContentFilter, text)
	if dec.Action == contentfilter.ActionMask {
		return dec.Sanitized, dec.Action
	}
	return text, dec.Action
}

func (h Handlers) isAdminPrincipal(ctx context.Context, viewer *access.Principal) bool {
	if viewer == nil || viewer.AccountID == "" || h.Accounts == nil {
		return false
	}
	acc, ok, err := h.Accounts.ByAccountID(ctx, viewer.AccountID)
	if err != nil || !ok {
		return false
	}
	for _, role := range acc.Roles {
		switch strings.ToLower(strings.TrimSpace(role)) {
		case "admin", "administrator", "superadmin", "root":
			return true
		}
	}
	return false
}

func (h Handlers) authorizeHostOrAdmin(ctx context.Context, topic api.Topic, p access.Principal) (isHost bool, isAdmin bool, allowed bool) {
	isHost = topic.IsHost(p.AccountID)
	isAdmin = h.isAdminPrincipal(ctx, &p)
	return isHost, isAdmin, isHost || isAdmin
}

func (h Handlers) fetchProfileMap(ctx context.Context, accountIDs []string) map[string]ProfileCard {
	if h.Profiles == nil || len(accountIDs) == 0 {
		return nil
	}
	unique := make([]string, 0, len(accountIDs))
	for _, id := range accountIDs {
		if id != "" && !slices.Contains(unique, id) {
			unique = append(unique, id)
		}
	}
	if len(unique) == 0 {
		return nil
	}
	cards, err := h.Profiles.BatchByAccountIDs(ctx, unique)
	if err != nil {
		return nil
	}
	return cards
}

func (h Handlers) requireTopic(w http.ResponseWriter, r *http.Request) (api.Topic, bool) {
	ref := strings.TrimSpace(r.PathValue("topicRef"))
	if ref == "" {
		h.writeErr(w, r, http.StatusNotFound, "topics.not_found")
		return api.Topic{}, false
	}
	topic, err := h.Store.GetTopic(r.Context(), ref)
	if errors.Is(err, api.ErrTopicNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "topics.not_found")
		return api.Topic{}, false
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "topics.service_unavailable")
		return api.Topic{}, false
	}
	return topic, true
}

func (h Handlers) buildTopicDetail(ctx context.Context, topic api.Topic, viewer *access.Principal, created *bool) TopicDetailDTO {
	var viewerID string
	if viewer != nil {
		viewerID = viewer.AccountID
	}

	accountIDs := make([]string, 0, len(topic.Hosts)+len(topic.PinnedWorks))
	for _, host := range topic.Hosts {
		accountIDs = append(accountIDs, host.AccountID)
	}

	resolvedPinned := make([]*content.WorkSummary, len(topic.PinnedWorks))
	if h.Works != nil {
		for i, ref := range topic.PinnedWorks {
			ws, found, err := h.Works.ResolveWork(ctx, viewerID, ref.WorkKind, ref.WorkID)
			if err == nil && found {
				copyWS := ws
				resolvedPinned[i] = &copyWS
				if ws.AuthorAccountID != "" {
					accountIDs = append(accountIDs, ws.AuthorAccountID)
				}
			}
		}
	}

	cards := h.fetchProfileMap(ctx, accountIDs)

	hosts := make([]TopicHostDTO, 0, len(topic.Hosts))
	for _, host := range topic.Hosts {
		card, hasCard := cards[host.AccountID]
		hosts = append(hosts, TopicHostDTO{
			UID:        host.UID,
			User:       toUserCard(card, hasCard),
			AssignedAt: formatMillis(host.AssignedAt),
		})
	}

	pinned := make([]PinnedWorkDTO, 0, len(topic.PinnedWorks))
	for i, ref := range topic.PinnedWorks {
		item := PinnedWorkDTO{
			WorkKind: ref.WorkKind,
			WorkID:   ref.WorkID,
		}
		if ws := resolvedPinned[i]; ws != nil {
			card, hasCard := cards[ws.AuthorAccountID]
			item.Work = toWorkSummaryDTO(*ws, toUserCard(card, hasCard))
		}
		pinned = append(pinned, item)
	}

	return TopicDetailDTO{
		TopicSummaryDTO: toTopicSummary(topic),
		Created:         created,
		Hosts:           hosts,
		PinnedWorks:     pinned,
		ViewerIsHost:    topic.IsHost(viewerID),
	}
}

func isValidWorkKind(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case api.WorkKindVideo, api.WorkKindMoment, api.WorkKindArticle, api.WorkKindCirclePost, api.WorkKindQuestion, api.WorkKindAudio,
		api.WorkKindIllustration, api.WorkKindManga, api.WorkKindPhoto, api.WorkKindEntry, api.WorkKindPoll, api.WorkKindDebate:
		return true
	default:
		return false
	}
}

func (h Handlers) createCoverUploadSession(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in CoverUploadSessionRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !h.Responder.Decode(w, r, &in) {
			return
		}
	} else if r.Body != nil {
		// Empty request bodies carry no JSON payload and can be discarded cleanly.
		_, _ = io.Copy(io.Discard, r.Body)
	}

	contentType := strings.TrimSpace(in.ContentType)
	if contentType == "" {
		contentType = "image/*"
	}
	if !strings.HasPrefix(strings.ToLower(contentType), "image/") {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_input")
		return
	}
	maxBytes := in.MaxBytes
	if maxBytes == 0 {
		maxBytes = defaultImageMaxByte
	}
	if maxBytes < 0 || maxBytes > hardImageMaxByte {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_input")
		return
	}
	if h.PurposeUpload == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "topics.upload_unavailable")
		return
	}

	release, originOK, allowed, retryAfter := admission.BeginSigningWithRetry(r.Context(), h.Admission, admission.VerifiedUUID(p.AccountID))
	if !originOK {
		h.writeErr(w, r, http.StatusForbidden, "topics.origin_denied")
		return
	}
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	grant, err := h.PurposeUpload.SignDirectUpload(r.Context(), p.AccountID, api.PurposeTopicCover, contentType, maxBytes)
	if err != nil || grant.AssetKey == "" || grant.UploadURL == "" {
		h.writeErr(w, r, http.StatusServiceUnavailable, "topics.upload_unavailable")
		return
	}
	expiresAt := formatMillis(grant.ExpiresAt)
	if expiresAt == "" {
		expiresAt = clock.Now(h.Clock).UTC().Add(660 * time.Second).Format(time.RFC3339)
	}
	h.Responder.Created(w, r, CoverUploadGrantDTO{
		AssetKey:  grant.AssetKey,
		UploadURL: grant.UploadURL,
		Method:    grant.Method,
		Headers:   grant.Headers,
		ExpiresAt: expiresAt,
		Purpose:   api.PurposeTopicCover,
	})
}

func (h Handlers) createOrEnsureTopic(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	var in EnsureTopicRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}

	name, normKey, ok := hashtag.NormalizeName(in.Name)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_name")
		return
	}
	summary := strings.TrimSpace(in.Summary)
	if utf8.RuneCountInString(summary) > maxSummaryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_input")
		return
	}
	category := strings.ToLower(strings.TrimSpace(in.Category))
	if utf8.RuneCountInString(category) > maxCategoryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_input")
		return
	}
	cover := strings.TrimSpace(in.Cover)

	var act contentfilter.Action
	if name, act = h.filterText(r.Context(), name); act == contentfilter.ActionReject {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.content_blocked")
		return
	}
	if summary, act = h.filterText(r.Context(), summary); act == contentfilter.ActionReject {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.content_blocked")
		return
	}
	// Re-normalize in case contentfilter masked characters.
	if maskedDisp, maskedNorm, valid := hashtag.NormalizeName(name); valid {
		name, normKey = maskedDisp, maskedNorm
	}

	topic, created, err := h.Store.EnsureTopic(r.Context(), api.EnsureTopicInput{
		Name:             name,
		NormalizedName:   normKey,
		Summary:          summary,
		Cover:            cover,
		Category:         category,
		CreatorAccountID: p.AccountID,
		CreatorUID:       p.UID,
		Now:              h.nowMillis(),
	})
	switch {
	case errors.Is(err, api.ErrInvalidTopicName):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_name")
	case errors.Is(err, api.ErrAssetOwnershipMismatch):
		h.writeErr(w, r, http.StatusForbidden, "topics.asset_ownership_mismatch")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "topics.service_unavailable")
	default:
		if created {
			h.purgeTrendingCache()
		}
		createdFlag := created
		detail := h.buildTopicDetail(r.Context(), topic, &p, &createdFlag)
		if created {
			h.Responder.Created(w, r, detail)
			return
		}
		h.Responder.OK(w, r, detail)
	}
}

func (h Handlers) listTopics(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var sub admission.Subject
	if viewer != nil {
		sub = admission.VerifiedUUID(viewer.AccountID)
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Lookup, sub)
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_pagination", errs...)
		return
	}
	sortMode := strings.ToLower(strings.TrimSpace(q.Get("sort")))
	if sortMode == "" {
		sortMode = api.TopicSortHot
	}
	if sortMode != api.TopicSortHot && sortMode != api.TopicSortWorks && sortMode != api.TopicSortLatest {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_pagination")
		return
	}
	category := strings.ToLower(strings.TrimSpace(q.Get("category")))
	if utf8.RuneCountInString(category) > maxCategoryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_input")
		return
	}
	search := strings.TrimSpace(q.Get("q"))
	if utf8.RuneCountInString(search) > maxSearchQueryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_input")
		return
	}

	rows, total, err := h.Store.ListTopics(r.Context(), api.ListTopicsQuery{
		Query:    search,
		Category: category,
		Sort:     sortMode,
		Page:     pg.Page,
		PageSize: pg.PageSize,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "topics.service_unavailable")
		return
	}
	items := make([]TopicSummaryDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toTopicSummary(row))
	}
	h.Responder.OK(w, r, items, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pg.Page,
			PageSize: pg.PageSize,
			Total:    total,
			HasMore:  int64(pg.Page*pg.PageSize) < total,
		},
	})
}

func (h Handlers) getTopic(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	topic, ok := h.requireTopic(w, r)
	if !ok {
		return
	}
	if topic.Status != api.TopicStatusActive && !h.isAdminPrincipal(r.Context(), viewer) {
		h.writeErr(w, r, http.StatusNotFound, "topics.not_found")
		return
	}
	h.Responder.OK(w, r, h.buildTopicDetail(r.Context(), topic, viewer, nil))
}

func (h Handlers) updateTopic(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	topic, ok := h.requireTopic(w, r)
	if !ok {
		return
	}
	_, isAdmin, allowed := h.authorizeHostOrAdmin(r.Context(), topic, p)
	if !allowed {
		h.writeErr(w, r, http.StatusForbidden, "topics.forbidden")
		return
	}

	rawBody, err := io.ReadAll(io.LimitReader(r.Body, maxPatchBodyBytes+1))
	if err != nil || len(rawBody) == 0 || len(rawBody) > maxPatchBodyBytes {
		h.writeErr(w, r, http.StatusBadRequest, "topics.invalid_input")
		return
	}
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(rawBody, &rawMap); err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "topics.invalid_input")
		return
	}
	var in UpdateTopicRequest
	dec := json.NewDecoder(strings.NewReader(string(rawBody)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "topics.invalid_input")
		return
	}
	_, in.PinnedWorksSet = rawMap["pinnedWorks"]

	cfg := h.settings(r.Context())
	upd := api.UpdateTopicInput{
		TopicID:        topic.TopicID,
		ActorAccountID: p.AccountID,
		Now:            h.nowMillis(),
	}
	if in.Summary != nil {
		s := strings.TrimSpace(*in.Summary)
		if utf8.RuneCountInString(s) > maxSummaryRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_input")
			return
		}
		var act contentfilter.Action
		if s, act = h.filterText(r.Context(), s); act == contentfilter.ActionReject {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.content_blocked")
			return
		}
		upd.Summary = &s
	}
	if in.Cover != nil {
		c := strings.TrimSpace(*in.Cover)
		upd.Cover = &c
	}
	if in.Category != nil {
		cat := strings.ToLower(strings.TrimSpace(*in.Category))
		if utf8.RuneCountInString(cat) > maxCategoryRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_input")
			return
		}
		upd.Category = &cat
	}
	if in.PinnedWorksSet {
		if len(in.PinnedWorks) > cfg.MaxPinnedWorksPerTopic {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_input")
			return
		}
		pinned := make([]api.PinnedWorkRef, 0, len(in.PinnedWorks))
		seen := make(map[string]struct{}, len(in.PinnedWorks))
		for _, pw := range in.PinnedWorks {
			kind := strings.ToLower(strings.TrimSpace(pw.WorkKind))
			wid := strings.TrimSpace(pw.WorkID)
			if !isValidWorkKind(kind) {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_work_kind")
				return
			}
			if wid == "" || len(wid) > maxWorkIDLen {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_input")
				return
			}
			key := kind + ":" + wid
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			pinned = append(pinned, api.PinnedWorkRef{WorkKind: kind, WorkID: wid})
		}
		upd.PinnedWorks = pinned
		upd.PinnedWorksSet = true
	}
	if in.Locked != nil {
		v := *in.Locked
		upd.Locked = &v
	}

	saved, err := h.Store.UpdateTopic(r.Context(), upd)
	if isAdmin {
		event := audit.Event{
			Action:  audit.Define("topics.admin.update"),
			Actor:   audit.UUID(p.AccountID),
			Object:  audit.Ref("topic", topic.TopicID),
			Outcome: audit.Succeeded,
		}
		if err != nil {
			if errors.Is(err, api.ErrTopicNotFound) || errors.Is(err, api.ErrAssetOwnershipMismatch) {
				event.Outcome = audit.Denied
			} else {
				event.Outcome = audit.WriteFailure(err)
			}
		}
		// Audit emission is non-fatal after topic profile update completes.
		_ = audit.Emit(r.Context(), h.Audit, event)
	}

	switch {
	case errors.Is(err, api.ErrTopicNotFound):
		h.writeErr(w, r, http.StatusNotFound, "topics.not_found")
	case errors.Is(err, api.ErrAssetOwnershipMismatch):
		h.writeErr(w, r, http.StatusForbidden, "topics.asset_ownership_mismatch")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "topics.service_unavailable")
	default:
		h.purgeTrendingCache()
		h.Responder.OK(w, r, h.buildTopicDetail(r.Context(), saved, &p, nil))
	}
}
