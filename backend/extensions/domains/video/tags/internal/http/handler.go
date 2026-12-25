package httpapi

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/locales"
)

const (
	permTagsModerate = "admin.tags.moderate"

	maxWikiLocales       = 32
	maxWikiSummaryRunes  = 300
	maxWikiDescRunes     = 10000
	maxEditCommentRunes  = 200
	maxLockReasonRunes   = 200
	maxCoverKeyRunes     = 256
	maxWorkIDRunes       = 128
	maxWikiPatchBodySize = 1 << 20
)

var validWorkKindRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)

// Guard structurally matches sessionguard.decisions@1.
type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	CheckCompliance(w http.ResponseWriter, r *http.Request, principal *access.Principal, contentRating string, youthApproved bool) (access.ComplianceDecision, bool)
}

// WorkLookup structurally matches space.work-lookup@1.
type WorkLookup interface {
	ResolveWork(ctx context.Context, viewerAccountID, kind, id string) (content.WorkSummary, bool, error)
}

// BlockRuleSet structurally matches blocking.content-policy@1.
type BlockRuleSet = domain.BlockRuleSet

// ContentPolicy structurally matches blocking.content-policy@1.
type ContentPolicy interface {
	ForAccount(context.Context, string) (BlockRuleSet, error)
	TextFilter(context.Context, string) (func(string) bool, error)
}

// ModeratorPermission structurally matches rbac.path@1.0.0.
type ModeratorPermission interface {
	AllowedPermission(context.Context, access.Principal, string) (bool, error)
}

type Handlers struct {
	Store          api.Repository
	ContentSources api.ContentRegistry
	Works          WorkLookup
	ContentPolicy  ContentPolicy
	Permissions    ModeratorPermission
	RuntimeCfg     runtimecfg.Reader
	Guard          Guard
	Responder      transport.Responder
	Admission      admission.Policy
	Audit          audit.Recorder
	Clock          clock.Source
}

func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		// Backward-compatible core CRUD & search routes
		{Method: http.MethodGet, Path: "/api/v1/tags", Handle: http.HandlerFunc(h.search)},
		{Method: http.MethodPost, Path: "/api/v1/tags", Handle: h.Guard.RequireActiveSession(h.create)},
		{Method: http.MethodGet, Path: "/api/v1/tags/{tagId}", Handle: http.HandlerFunc(h.getByID)},
		{Method: http.MethodPatch, Path: "/api/v1/tags/{tagId}", Handle: h.Guard.RequireActiveSession(h.update)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/tags/{tagId}", Permission: permTagsModerate, Handle: h.Guard.RequirePermission(permTagsModerate, h.adminDelete)},

		// Tag wiki & details
		{Method: http.MethodGet, Path: "/api/v1/tags/{tagId}/wiki", Handle: h.Guard.Optional(h.getWiki)},
		{Method: http.MethodPatch, Path: "/api/v1/tags/{tagId}/wiki", Handle: h.Guard.RequireActiveSession(h.updateWiki)},
		{Method: http.MethodGet, Path: "/api/v1/tags/{tagId}/wiki/revisions", Handle: http.HandlerFunc(h.listWikiRevisions)},

		// User tag subscriptions
		{Method: http.MethodPut, Path: "/api/v1/tags/{tagId}/subscription", Handle: h.Guard.RequireActiveSession(h.subscribe)},
		{Method: http.MethodDelete, Path: "/api/v1/tags/{tagId}/subscription", Handle: h.Guard.RequireSession(h.unsubscribe)},
		{Method: http.MethodGet, Path: "/api/v1/me/subscribed-tags", Handle: h.Guard.RequireSession(h.listSubscribedTags)},

		// Cross-genre tag aggregation feeds
		{Method: http.MethodGet, Path: "/api/v1/tags/{tagId}/works", Handle: h.Guard.Optional(h.listTagWorks)},

		// Admin hierarchy, synonym merge, high-heat lock & featured curation
		{Method: http.MethodPut, Path: "/api/v1/admin/tags/{tagId}/parents/{parentTagId}", Permission: permTagsModerate, Handle: h.Guard.RequirePermission(permTagsModerate, h.adminAddParent)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/tags/{tagId}/parents/{parentTagId}", Permission: permTagsModerate, Handle: h.Guard.RequirePermission(permTagsModerate, h.adminRemoveParent)},
		{Method: http.MethodPost, Path: "/api/v1/admin/tags/{tagId}/merge", Permission: permTagsModerate, Handle: h.Guard.RequirePermission(permTagsModerate, h.adminMergeTag)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/tags/{tagId}/merge", Permission: permTagsModerate, Handle: h.Guard.RequirePermission(permTagsModerate, h.adminUnmergeTag)},
		{Method: http.MethodPut, Path: "/api/v1/admin/tags/{tagId}/lock", Permission: permTagsModerate, Handle: h.Guard.RequirePermission(permTagsModerate, h.adminLockTag)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/tags/{tagId}/lock", Permission: permTagsModerate, Handle: h.Guard.RequirePermission(permTagsModerate, h.adminUnlockTag)},
		{Method: http.MethodPut, Path: "/api/v1/admin/tags/{tagId}/featured", Permission: permTagsModerate, Handle: h.Guard.RequirePermission(permTagsModerate, h.adminSetFeatured)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/tags/{tagId}/featured/{kind}/{workId}", Permission: permTagsModerate, Handle: h.Guard.RequirePermission(permTagsModerate, h.adminRemoveFeatured)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "tags"
		rt.OperationName = rt.ID
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

func (h Handlers) nowMillis() int64 {
	return clock.Now(h.Clock).UnixMilli()
}

func (h Handlers) settings(ctx context.Context) config.Settings {
	return config.Load(ctx, h.RuntimeCfg)
}

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string, details ...transport.FieldError) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil, details...)
}

func (h Handlers) writeRateLimited(w http.ResponseWriter, r *http.Request, retryAfter int) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "tags.rate_limited", nil)
}

func (h Handlers) isTagModerator(ctx context.Context, p access.Principal) bool {
	if h.Permissions == nil {
		return false
	}
	ok, err := h.Permissions.AllowedPermission(ctx, p, permTagsModerate)
	return err == nil && ok
}

// evaluateUsageAndLock computes effective usage count (max of stored usageCount and live
// passive content source counts) and determines manual vs heat-based lock status.
func (h Handlers) evaluateUsageAndLock(ctx context.Context, tag api.Tag, cfg config.Settings) (usage int64, effectiveLocked, manualLocked, heatLocked bool) {
	usage = tag.UsageCount
	if h.ContentSources != nil {
		sources := h.ContentSources.ListSources()
		if len(sources) > 0 {
			expanded, err := h.Store.ExpandQueryIDs(ctx, []int64{tag.TagID}, false)
			if err != nil || len(expanded) == 0 {
				expanded = []int64{tag.TagID}
			}
			var liveSum int64
			for _, src := range sources {
				if src.CountByTags == nil {
					continue
				}
				if n, err := src.CountByTags(ctx, expanded); err == nil && n > 0 {
					liveSum += n
				}
			}
			if liveSum > usage {
				usage = liveSum
			}
		}
	}
	manualLocked = tag.Locked
	if !tag.AutoLockExempt && cfg.AutoLockUsageThreshold > 0 && usage >= int64(cfg.AutoLockUsageThreshold) {
		heatLocked = true
	}
	effectiveLocked = manualLocked || heatLocked
	return usage, effectiveLocked, manualLocked, heatLocked
}

func parsePositiveTagID(raw string) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func validateLocalizedNames(raw []LocalizedNameDTO) ([]api.LocalizedName, string) {
	if len(raw) == 0 || len(raw) > 32 {
		return nil, "tags.invalid_input"
	}
	names := make([]api.LocalizedName, 0, len(raw))
	seenLocale := map[string]bool{}
	for _, n := range raw {
		loc := strings.TrimSpace(n.Locale)
		if !expression.IsCanonicalBCP47(loc) {
			return nil, "tags.invalid_locale"
		}
		if seenLocale[strings.ToLower(loc)] {
			return nil, "tags.invalid_input"
		}
		seenLocale[strings.ToLower(loc)] = true
		primary := strings.TrimSpace(n.PrimaryName)
		if primary == "" || utf8.RuneCountInString(primary) > 40 {
			return nil, "tags.invalid_input"
		}
		var aliases []string
		for _, a := range n.Aliases {
			a = strings.TrimSpace(a)
			if a == "" {
				continue
			}
			if utf8.RuneCountInString(a) > 40 {
				return nil, "tags.invalid_input"
			}
			aliases = append(aliases, a)
		}
		names = append(names, api.LocalizedName{Locale: loc, PrimaryName: primary, Aliases: aliases})
	}
	return names, ""
}

func (h Handlers) search(w http.ResponseWriter, r *http.Request) {
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_pagination", errs...)
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("query"))
	if utf8.RuneCountInString(query) > 64 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_input")
		return
	}
	var ids []int64
	if rawIDs := strings.TrimSpace(r.URL.Query().Get("ids")); rawIDs != "" {
		for _, part := range strings.Split(rawIDs, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			id, ok := parsePositiveTagID(part)
			if !ok {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_id")
				return
			}
			ids = append(ids, id)
			if len(ids) > 100 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_input")
				return
			}
		}
	}
	rows, total, err := h.Store.Search(r.Context(), api.SearchQuery{
		Query:           query,
		IDs:             ids,
		AcceptedLocales: transport.AcceptedLocales(r.Context()),
		Page:            pg.Page,
		PageSize:        pg.PageSize,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
		return
	}
	out := make([]TagData, 0, len(rows))
	for _, row := range rows {
		out = append(out, toTagData(row))
	}
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) getByID(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePositiveTagID(r.PathValue("tagId"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_id")
		return
	}
	row, err := h.Store.GetByID(r.Context(), id, transport.AcceptedLocales(r.Context()))
	switch {
	case err == nil:
		h.Responder.OK(w, r, toTagData(row))
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "tags.not_found")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
	}
}

func (h Handlers) create(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	cfg := h.settings(r.Context())
	if !cfg.AllowUserCreateTags && !h.isTagModerator(r.Context(), p) {
		h.writeErr(w, r, http.StatusForbidden, "tags.user_creation_disabled")
		return
	}
	var in CreateTagRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if len(in.Names) == 0 || len(in.Names) > 32 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_input")
		return
	}
	defLocale := strings.TrimSpace(in.DefaultLocale)
	if defLocale == "" {
		defLocale = strings.TrimSpace(in.Names[0].Locale)
	}
	if !expression.IsCanonicalBCP47(defLocale) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_locale")
		return
	}
	names, errCode := validateLocalizedNames(in.Names)
	if errCode != "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, errCode)
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	saved, err := h.Store.Create(r.Context(), api.CreateInput{
		DefaultLocale: defLocale,
		Names:         names,
		Now:           h.nowMillis(),
	})
	switch {
	case err == nil:
		h.Responder.Created(w, r, toTagData(saved))
	case errors.Is(err, api.ErrDuplicate):
		h.writeErr(w, r, http.StatusConflict, "tags.duplicate_name")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
	}
}

func (h Handlers) update(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	id, ok := parsePositiveTagID(r.PathValue("tagId"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_id")
		return
	}
	var in UpdateTagRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	var defPtr *string
	if def := strings.TrimSpace(in.DefaultLocale); def != "" {
		if !expression.IsCanonicalBCP47(def) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_locale")
			return
		}
		defPtr = &def
	}
	var names []api.LocalizedName
	if len(in.Names) > 0 {
		var errCode string
		names, errCode = validateLocalizedNames(in.Names)
		if errCode != "" {
			h.writeErr(w, r, http.StatusUnprocessableEntity, errCode)
			return
		}
	}
	if defPtr == nil && len(names) == 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_input")
		return
	}

	existing, err := h.Store.GetByID(r.Context(), id, nil)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "tags.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
		return
	}
	if existing.MergedIntoTagID > 0 {
		h.writeErr(w, r, http.StatusConflict, "tags.tag_merged")
		return
	}
	cfg := h.settings(r.Context())
	_, effectiveLocked, _, _ := h.evaluateUsageAndLock(r.Context(), existing, cfg)
	if effectiveLocked && !h.isTagModerator(r.Context(), p) {
		h.writeErr(w, r, http.StatusForbidden, "tags.locked")
		return
	}

	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	updated, err := h.Store.Update(r.Context(), api.UpdateInput{
		TagID:         id,
		DefaultLocale: defPtr,
		Names:         names,
		Now:           h.nowMillis(),
	})
	switch {
	case err == nil:
		h.Responder.OK(w, r, toTagData(updated))
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "tags.not_found")
	case errors.Is(err, api.ErrDuplicate):
		h.writeErr(w, r, http.StatusConflict, "tags.duplicate_name")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
	}
}

func (h Handlers) adminDelete(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	id, ok := parsePositiveTagID(r.PathValue("tagId"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_id")
		return
	}
	err := h.Store.Delete(r.Context(), id)
	event := audit.Event{Action: audit.Define("tags.admin.delete"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("video_tag", strconv.FormatInt(id, 10)), Outcome: audit.Succeeded}
	switch {
	case err == nil:
		audit.Emit(r.Context(), h.Audit, event)
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "tags.not_found")
	default:
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
	}
}
