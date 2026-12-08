// Package httpapi implements the HTTP transport handlers for domains.wiki.
package httpapi

import (
	"context"
	"errors"
	"io"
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
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/internal/richtext"
)

const (
	AdminModeratePermission = "admin.wiki.moderate"

	maxTitleRunes         = 200
	maxSummaryRunes       = 500
	maxCategoryRunes      = 64
	maxChangeSummaryRunes = 300
	maxReviewNoteRunes    = 500
	maxLockReasonRunes    = 300
	maxSearchQueryRunes   = 100
	maxGlossaryKeyRunes   = 120
	defaultImageMaxBytes  = 10 * 1024 * 1024
	hardImageMaxBytes     = 20 * 1024 * 1024
)

// Guard structurally matches sessionguard.decisions@1.
type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

// PermissionChecker structurally matches rbac.path@1.
type PermissionChecker interface {
	AllowedPermission(context.Context, access.Principal, string) (bool, error)
}

// ResolvedTagCard structurally matches tags.resolve@1 without cross-leaf imports.
type ResolvedTagCard = struct {
	TagID           int64
	CanonicalTagID  int64
	DefaultLocale   string
	DisplayName     string
	MergedIntoTagID int64
	Locked          bool
}

// TagResolver structurally matches tags.resolve@1 without cross-leaf imports.
type TagResolver interface {
	CanonicalizeIDs(ctx context.Context, ids []int64) ([]int64, error)
	ExpandQueryIDs(ctx context.Context, ids []int64, includeChildren bool) ([]int64, error)
	BatchCardsLocalized(ctx context.Context, ids []int64, locales []string) (map[int64]ResolvedTagCard, error)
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

// Handlers binds all HTTP routes owned by domains.wiki.
type Handlers struct {
	Store         api.Store
	Richtext      *richtext.Processor
	Guard         Guard
	Responder     transport.Responder
	RuntimeCfg    runtimecfg.Reader
	Tags          TagResolver
	Permissions   PermissionChecker
	Profiles      ProfileCards
	PurposeUpload PurposeUploadSigner
	ContentFilter contentfilter.Checker
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
}

func (h Handlers) processor() *richtext.Processor {
	if h.Richtext != nil {
		return h.Richtext
	}
	return richtext.New()
}

// Register contributes all 16 HTTP endpoints owned by domains.wiki.
func (h Handlers) Register(routes transport.Routes) error {
	if h.Richtext == nil {
		h.Richtext = richtext.New()
	}
	for _, rt := range []transport.Route{
		{Method: http.MethodPost, Path: "/api/v1/wiki/image-upload-sessions", Handle: h.Guard.RequireActiveSession(h.createImageUploadSession)},
		{Method: http.MethodPost, Path: "/api/v1/wiki/entries", Handle: h.Guard.RequireActiveSession(h.createEntry)},
		{Method: http.MethodGet, Path: "/api/v1/wiki/entries", Handle: h.Guard.Optional(h.listEntries)},
		{Method: http.MethodGet, Path: "/api/v1/wiki/entries/{entryRef}", Handle: h.Guard.Optional(h.getEntry)},

		{Method: http.MethodPost, Path: "/api/v1/wiki/entries/{entryRef}/proposals", Handle: h.Guard.RequireActiveSession(h.createProposal)},
		{Method: http.MethodGet, Path: "/api/v1/wiki/entries/{entryRef}/proposals", Handle: h.Guard.Optional(h.listProposals)},
		{Method: http.MethodGet, Path: "/api/v1/wiki/proposals/{proposalId}", Handle: h.Guard.Optional(h.getProposal)},
		{Method: http.MethodDelete, Path: "/api/v1/wiki/proposals/{proposalId}", Handle: h.Guard.RequireSession(h.withdrawProposal)},

		{Method: http.MethodGet, Path: "/api/v1/wiki/entries/{entryRef}/revisions", Handle: h.Guard.Optional(h.listRevisions)},
		{Method: http.MethodGet, Path: "/api/v1/wiki/entries/{entryRef}/revisions/diff", Handle: h.Guard.Optional(h.diffRevisions)},

		{Method: http.MethodPost, Path: "/api/v1/wiki/glossary/batch", Handle: h.Guard.Optional(h.batchGlossary)},

		{Method: http.MethodPost, Path: "/api/v1/admin/wiki/proposals/{proposalId}/approve", Permission: AdminModeratePermission, Handle: h.Guard.RequirePermission(AdminModeratePermission, h.adminApproveProposal)},
		{Method: http.MethodPost, Path: "/api/v1/admin/wiki/proposals/{proposalId}/reject", Permission: AdminModeratePermission, Handle: h.Guard.RequirePermission(AdminModeratePermission, h.adminRejectProposal)},
		{Method: http.MethodPost, Path: "/api/v1/admin/wiki/entries/{entryRef}/rollback", Permission: AdminModeratePermission, Handle: h.Guard.RequirePermission(AdminModeratePermission, h.adminRollbackEntry)},
		{Method: http.MethodPut, Path: "/api/v1/admin/wiki/entries/{entryRef}/lock", Permission: AdminModeratePermission, Handle: h.Guard.RequirePermission(AdminModeratePermission, h.adminLockEntry)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/wiki/entries/{entryRef}/lock", Permission: AdminModeratePermission, Handle: h.Guard.RequirePermission(AdminModeratePermission, h.adminUnlockEntry)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "wiki"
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
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "wiki.rate_limited", nil)
}

func (h Handlers) requireEnabled(w http.ResponseWriter, r *http.Request) (config.Settings, bool) {
	cfg := config.Load(r.Context(), h.RuntimeCfg)
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.feature_disabled")
		return cfg, false
	}
	return cfg, true
}

func (h Handlers) checkContentFilter(ctx context.Context, parts ...string) bool {
	if h.ContentFilter == nil {
		return true
	}
	combined := strings.TrimSpace(strings.Join(parts, "\n"))
	if combined == "" {
		return true
	}
	dec := contentfilter.Check(ctx, h.ContentFilter, combined)
	return dec.Action != contentfilter.ActionReject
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

func (h Handlers) fetchTagCards(ctx context.Context, ids []int64, reqLocales []string) map[int64]ResolvedTagCard {
	if h.Tags == nil || len(ids) == 0 {
		return nil
	}
	unique := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id > 0 && !slices.Contains(unique, id) {
			unique = append(unique, id)
		}
	}
	if len(unique) == 0 {
		return nil
	}
	cards, err := h.Tags.BatchCardsLocalized(ctx, unique, reqLocales)
	if err != nil {
		return nil
	}
	return cards
}

func (h Handlers) normalizeAndCanonicalizeTags(ctx context.Context, raw []int64, maxTags int) ([]int64, bool, error) {
	if len(raw) > maxTags {
		return nil, false, nil
	}
	clean := make([]int64, 0, len(raw))
	for _, id := range raw {
		if id <= 0 {
			return nil, false, nil
		}
		if !slices.Contains(clean, id) {
			clean = append(clean, id)
		}
	}
	if len(clean) == 0 || h.Tags == nil {
		return clean, true, nil
	}
	canonical, err := h.Tags.CanonicalizeIDs(ctx, clean)
	if err != nil {
		return nil, false, err
	}
	dedup := make([]int64, 0, len(canonical))
	for _, id := range canonical {
		if id > 0 && !slices.Contains(dedup, id) {
			dedup = append(dedup, id)
		}
	}
	if len(dedup) > maxTags {
		return nil, false, nil
	}
	return dedup, true, nil
}

func (h Handlers) createImageUploadSession(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := h.requireEnabled(w, r); !ok {
		return
	}
	var in ImageUploadSessionRequest
	if !decodeOptionalBody(h, w, r, &in) {
		return
	}
	contentType := strings.TrimSpace(in.ContentType)
	if contentType == "" {
		contentType = "image/*"
	}
	if !strings.HasPrefix(strings.ToLower(contentType), "image/") {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_input")
		return
	}
	maxBytes := in.MaxBytes
	if maxBytes == 0 {
		maxBytes = defaultImageMaxBytes
	}
	if maxBytes < 0 || maxBytes > hardImageMaxBytes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_input")
		return
	}
	if h.PurposeUpload == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.upload_unavailable")
		return
	}

	release, originOK, allowed, retryAfter := admission.BeginSigningWithRetry(r.Context(), h.Admission, admission.VerifiedUUID(p.AccountID))
	if !originOK {
		h.writeErr(w, r, http.StatusForbidden, "wiki.origin_denied")
		return
	}
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	grant, err := h.PurposeUpload.SignDirectUpload(r.Context(), p.AccountID, api.PurposeWikiImage, contentType, maxBytes)
	if err != nil || grant.AssetKey == "" || grant.UploadURL == "" {
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.upload_unavailable")
		return
	}
	expiresAt := formatMillis(grant.ExpiresAt)
	if expiresAt == "" {
		expiresAt = clock.Now(h.Clock).UTC().Add(660 * time.Second).Format(time.RFC3339)
	}
	h.Responder.Created(w, r, ImageUploadGrantDTO{
		AssetKey:  grant.AssetKey,
		UploadURL: grant.UploadURL,
		Method:    grant.Method,
		Headers:   grant.Headers,
		ExpiresAt: expiresAt,
		Purpose:   api.PurposeWikiImage,
	})
}

func (h Handlers) createEntry(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	cfg, ok := h.requireEnabled(w, r)
	if !ok {
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	var in CreateEntryRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}

	title := strings.TrimSpace(in.Title)
	summary := strings.TrimSpace(in.Summary)
	category := strings.ToLower(strings.TrimSpace(in.Category))
	coverKey := strings.TrimSpace(in.CoverKey)
	changeSummary := strings.TrimSpace(in.ChangeSummary)
	if title == "" || utf8.RuneCountInString(title) > maxTitleRunes ||
		utf8.RuneCountInString(summary) > maxSummaryRunes ||
		utf8.RuneCountInString(category) > maxCategoryRunes ||
		utf8.RuneCountInString(changeSummary) > maxChangeSummaryRunes ||
		len(coverKey) > 256 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_input")
		return
	}

	slugSource := strings.TrimSpace(in.Slug)
	if slugSource == "" {
		slugSource = title
	}
	slug, slugOK := richtext.NormalizeSlug(slugSource)
	if !slugOK {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_slug")
		return
	}

	aliases, aliasErr := richtext.NormalizeAliases(in.Aliases, cfg.MaxAliasesPerEntry)
	if aliasErr != nil {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_aliases")
		return
	}

	tagIDs, tagsValid, tagErr := h.normalizeAndCanonicalizeTags(r.Context(), in.TagIDs, cfg.MaxTagsPerEntry)
	if tagErr != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
		return
	}
	if !tagsValid {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_input")
		return
	}

	rendered, procErr := h.processor().Process(in.BodyMarkdown, cfg.MaxBodyRunes)
	if procErr != nil {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_body")
		return
	}

	if !h.checkContentFilter(r.Context(), title, summary, rendered.BodyMarkdown, strings.Join(aliases, " ")) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.content_blocked")
		return
	}

	imageKeys := slices.Clone(rendered.ImageKeys)
	for _, rawKey := range in.ImageKeys {
		k := strings.TrimSpace(rawKey)
		if k == "" || len(k) > 256 {
			continue
		}
		if !slices.Contains(imageKeys, k) && len(imageKeys) < richtext.MaxInlineImages {
			imageKeys = append(imageKeys, k)
		}
	}

	saved, err := h.Store.CreateEntry(r.Context(), api.CreateEntryInput{
		Slug:             slug,
		Title:            title,
		Aliases:          aliases,
		Summary:          summary,
		BodyMarkdown:     rendered.BodyMarkdown,
		BodyHTML:         rendered.BodyHTML,
		TOC:              rendered.TOC,
		CoverKey:         coverKey,
		ImageKeys:        imageKeys,
		TagIDs:           tagIDs,
		Category:         category,
		CreatorAccountID: p.AccountID,
		CreatorUID:       p.UID,
		ChangeSummary:    changeSummary,
		Now:              clock.Now(h.Clock).UnixMilli(),
	})
	switch {
	case errors.Is(err, api.ErrSlugExists):
		h.writeErr(w, r, http.StatusConflict, "wiki.slug_exists")
		return
	case errors.Is(err, api.ErrAssetOwnershipMismatch):
		h.writeErr(w, r, http.StatusForbidden, "wiki.asset_ownership_mismatch")
		return
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
		return
	}

	profiles := h.fetchProfileMap(r.Context(), []string{saved.CreatorAccountID})
	tagCards := h.fetchTagCards(r.Context(), saved.TagIDs, transport.AcceptedLocales(r.Context()))
	h.Responder.Created(w, r, toEntryDetail(saved, profiles, tagCards))
}

func (h Handlers) listEntries(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := h.requireEnabled(w, r); !ok {
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Lookup, lookupSubject(viewer))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_pagination", errs...)
		return
	}

	keyword := strings.TrimSpace(q.Get("q"))
	if utf8.RuneCountInString(keyword) > maxSearchQueryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_input")
		return
	}
	category := strings.ToLower(strings.TrimSpace(q.Get("category")))
	if utf8.RuneCountInString(category) > maxCategoryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_input")
		return
	}

	var lockedFilter *bool
	if rawLocked := strings.TrimSpace(q.Get("locked")); rawLocked != "" {
		parsedLocked, parseErr := strconv.ParseBool(rawLocked)
		if parseErr != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_input")
			return
		}
		lockedFilter = &parsedLocked
	}

	tagIDs, ok := parseTagIDsParam(q.Get("tagIds"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_input")
		return
	}
	if len(tagIDs) > 0 && h.Tags != nil {
		if expanded, err := h.Tags.ExpandQueryIDs(r.Context(), tagIDs, true); err == nil && len(expanded) > 0 {
			tagIDs = expanded
		}
	}

	rows, total, err := h.Store.ListEntries(r.Context(), api.ListEntriesQuery{
		Query:    keyword,
		Category: category,
		TagIDs:   tagIDs,
		Locked:   lockedFilter,
		Page:     pg.Page,
		PageSize: pg.PageSize,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
		return
	}

	accountIDs := make([]string, 0, len(rows)*2)
	allTagIDs := make([]int64, 0, len(rows)*2)
	for _, row := range rows {
		accountIDs = append(accountIDs, row.CreatorAccountID, row.LastEditorAccountID)
		allTagIDs = append(allTagIDs, row.TagIDs...)
	}
	profiles := h.fetchProfileMap(r.Context(), accountIDs)
	tagCards := h.fetchTagCards(r.Context(), allTagIDs, transport.AcceptedLocales(r.Context()))

	items := make([]EntrySummaryDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toEntrySummary(row, profiles, tagCards))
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

func (h Handlers) getEntry(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := h.requireEnabled(w, r); !ok {
		return
	}
	entryRef := strings.TrimSpace(r.PathValue("entryRef"))
	if entryRef == "" {
		h.writeErr(w, r, http.StatusNotFound, "wiki.not_found")
		return
	}
	entry, err := h.Store.GetEntryByRef(r.Context(), entryRef)
	if errors.Is(err, api.ErrNotFound) || (err == nil && entry.Status != api.StatusPublished) {
		h.writeErr(w, r, http.StatusNotFound, "wiki.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
		return
	}
	profiles := h.fetchProfileMap(r.Context(), []string{entry.CreatorAccountID, entry.LastEditorAccountID})
	tagCards := h.fetchTagCards(r.Context(), entry.TagIDs, transport.AcceptedLocales(r.Context()))
	h.Responder.OK(w, r, toEntryDetail(entry, profiles, tagCards))
}

func (h Handlers) batchGlossary(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	cfg, ok := h.requireEnabled(w, r)
	if !ok {
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Lookup, lookupSubject(viewer))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	var in BatchGlossaryRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if len(in.Keys) > cfg.GlossaryBatchMaxSize {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.batch_too_large")
		return
	}
	cleaned := make([]string, 0, len(in.Keys))
	for _, raw := range in.Keys {
		k := strings.TrimSpace(raw)
		if k == "" {
			continue
		}
		if utf8.RuneCountInString(k) > maxGlossaryKeyRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_input")
			return
		}
		cleaned = append(cleaned, k)
	}
	if len(cleaned) == 0 {
		h.Responder.OK(w, r, BatchGlossaryResponseDTO{Items: map[string]GlossaryCardDTO{}})
		return
	}

	cards, err := h.Store.BatchGlossary(r.Context(), cleaned)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
		return
	}
	items := make(map[string]GlossaryCardDTO, len(cards))
	for k, c := range cards {
		items[k] = toGlossaryCardDTO(c)
	}
	h.Responder.OK(w, r, BatchGlossaryResponseDTO{Items: items})
}

func decodeOptionalBody(h Handlers, w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil || r.ContentLength == 0 {
		if r.Body != nil {
			// Drain empty body cleanly before handler execution.
			_, _ = io.Copy(io.Discard, r.Body)
		}
		return true
	}
	return h.Responder.Decode(w, r, dst)
}

func lookupSubject(viewer *access.Principal) admission.Subject {
	if viewer != nil && viewer.AccountID != "" {
		return admission.VerifiedUUID(viewer.AccountID)
	}
	return admission.Subject{}
}

func parseTagIDsParam(raw string) ([]int64, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, true
	}
	parts := strings.Split(trimmed, ",")
	if len(parts) > 50 {
		return nil, false
	}
	out := make([]int64, 0, len(parts))
	for _, part := range parts {
		s := strings.TrimSpace(part)
		if s == "" {
			continue
		}
		id, err := strconv.ParseInt(s, 10, 64)
		if err != nil || id <= 0 {
			return nil, false
		}
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out, true
}
