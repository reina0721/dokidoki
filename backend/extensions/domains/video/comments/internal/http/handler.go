package httpapi

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/geoip"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/locales"
)

const (
	commentImageMaxBytes  int64 = 10 << 20
	maxCommentTextRunes         = 2000
	maxQuoteExcerptRunes        = 300
	maxCommentImages            = 4
	defaultPreviewReplies       = 3
	maxPreviewReplies           = 5
)

var validTargetTypeRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)

type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

// DirectUploadGrant structurally matches assets.purpose-upload@1.0.0.
type DirectUploadGrant = domain.DirectUploadGrant

type PurposeUploadSigner interface {
	SignDirectUpload(ctx context.Context, owner, purpose, contentType string, maxBytes int64) (DirectUploadGrant, error)
}

// ModeratorPermission structurally matches rbac.path@1.0.0.
type ModeratorPermission interface {
	AllowedPermission(context.Context, access.Principal, string) (bool, error)
}

type Handlers struct {
	Store         api.Store
	Guard         Guard
	Responder     transport.Responder
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
	PurposeUpload PurposeUploadSigner
	PeerExtractor geoip.PeerExtractor
	GeoIP         geoip.Lookup
	Permissions   ModeratorPermission
}

func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodGet, Path: "/api/v1/videos/{videoRef}/comments", Handle: h.Guard.Optional(h.listVideo)},
		{Method: http.MethodPost, Path: "/api/v1/videos/{videoRef}/comments", PATScope: "comments:write", Handle: h.Guard.RequireActiveSession(h.createVideo)},
		{Method: http.MethodGet, Path: "/api/v1/comments/{targetType}/{targetRef}", Handle: h.Guard.Optional(h.listPolymorphic)},
		{Method: http.MethodPost, Path: "/api/v1/comments/{targetType}/{targetRef}", PATScope: "comments:write", Handle: h.Guard.RequireActiveSession(h.createPolymorphic)},
		{Method: http.MethodPost, Path: "/api/v1/comments/image-upload-sessions", PATScope: "comments:write", Handle: h.Guard.RequireActiveSession(h.createImageUploadSession)},
		{Method: http.MethodGet, Path: "/api/v1/comments/{commentId}/replies", Handle: h.Guard.Optional(h.listReplies)},
		{Method: http.MethodGet, Path: "/api/v1/comments/{commentId}/thread", Handle: h.Guard.Optional(h.getThread)},
		{Method: http.MethodDelete, Path: "/api/v1/comments/{commentId}", PATScope: "comments:write", Handle: h.Guard.RequireSession(h.deleteOwned)},
		{Method: http.MethodGet, Path: "/api/v1/admin/comments", Permission: "admin.comments.moderate", Handle: h.Guard.RequirePermission("admin.comments.moderate", h.adminListComments)},
		{Method: http.MethodPost, Path: "/api/v1/admin/comments/batch-delete", Permission: "admin.comments.moderate", Handle: h.Guard.RequirePermission("admin.comments.moderate", h.adminBatchDeleteComments)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/comments/{commentId}", Permission: "admin.comments.moderate", Handle: h.Guard.RequirePermission("admin.comments.moderate", h.adminDelete)},
		{Method: http.MethodPut, Path: "/api/v1/comments/{commentId}/vote", PATScope: "comments:write", Handle: h.Guard.RequireActiveSession(h.vote)},
		{Method: http.MethodDelete, Path: "/api/v1/comments/{commentId}/vote", PATScope: "comments:write", Handle: h.Guard.RequireSession(h.removeVote)},
		{Method: http.MethodPut, Path: "/api/v1/comments/{commentId}/pin", Handle: h.Guard.RequireActiveSession(h.pin)},
		{Method: http.MethodDelete, Path: "/api/v1/comments/{commentId}/pin", Handle: h.Guard.RequireSession(h.unpin)},
		{Method: http.MethodPut, Path: "/api/v1/comments/{commentId}/feature", Handle: h.Guard.RequireActiveSession(h.feature)},
		{Method: http.MethodDelete, Path: "/api/v1/comments/{commentId}/feature", Handle: h.Guard.RequireSession(h.unfeature)},
		{Method: http.MethodGet, Path: "/api/v1/comments/{targetType}/{targetRef}/pending", Handle: h.Guard.RequireSession(h.listPending)},
		{Method: http.MethodPost, Path: "/api/v1/comments/{commentId}/approve", Handle: h.Guard.RequireActiveSession(h.approve)},
		{Method: http.MethodPost, Path: "/api/v1/comments/{commentId}/reject", Handle: h.Guard.RequireActiveSession(h.reject)},
		{Method: http.MethodGet, Path: "/api/v1/comments/{targetType}/{targetRef}/paragraph-counts", Handle: h.Guard.Optional(h.paragraphCounts)},
		{Method: http.MethodGet, Path: "/api/v1/comments/{targetType}/{targetRef}/block-counts", Handle: h.Guard.Optional(h.blockCounts)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "comments"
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
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "comments.rate_limited", nil)
}

func (h Handlers) isCommentAdmin(ctx context.Context, p access.Principal) bool {
	if h.Permissions == nil {
		return false
	}
	ok, err := h.Permissions.AllowedPermission(ctx, p, "admin.comments.moderate")
	return err == nil && ok
}

func (h Handlers) resolveIPRegion(r *http.Request) *api.IPRegion {
	if h.PeerExtractor == nil || h.GeoIP == nil {
		return nil
	}
	addr, ok := h.PeerExtractor.ClientIP(r)
	if !ok {
		return nil
	}
	loc, found, err := h.GeoIP.LookupIP(r.Context(), addr, transport.AcceptedLocales(r.Context()))
	if err != nil || !found {
		return nil
	}
	region := strings.TrimSpace(loc.DisplayRegion())
	cc := strings.ToUpper(strings.TrimSpace(loc.CountryCode))
	if cc == "" && region == "" {
		return nil
	}
	return &api.IPRegion{CountryCode: cc, RegionName: region}
}

func (h Handlers) listVideo(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	h.listForTarget(w, r, viewer, api.DefaultTargetType, strings.TrimSpace(r.PathValue("videoRef")), "floor", "asc", true)
}

func (h Handlers) listPolymorphic(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	targetType := strings.ToLower(strings.TrimSpace(r.PathValue("targetType")))
	if !validTargetTypeRe.MatchString(targetType) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_target_type")
		return
	}
	h.listForTarget(w, r, viewer, targetType, strings.TrimSpace(r.PathValue("targetRef")), "hot", "desc", false)
}

func parseOptionalBool(raw string) (val bool, valid bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "false", "0":
		return false, true
	case "true", "1":
		return true, true
	default:
		return false, false
	}
}

func (h Handlers) listForTarget(w http.ResponseWriter, r *http.Request, viewer *access.Principal, targetType, ref, defaultSort, defaultOrder string, legacyVideoRoute bool) {
	if ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_ref")
		return
	}
	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, []string{"hot", "floor", "createdAt"}, defaultSort, defaultOrder)
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_pagination", errs...)
		return
	}
	// If caller explicitly selected sortBy=hot without sortOrder on legacy video route, sort descending.
	if pg.SortBy == "hot" && strings.TrimSpace(q.Get("sortOrder")) == "" {
		pg.SortOrder = "desc"
	}
	authorOnly, ok := parseOptionalBool(q.Get("authorOnly"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_pagination")
		return
	}
	previewReplies := defaultPreviewReplies
	if raw := strings.TrimSpace(q.Get("previewReplies")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > maxPreviewReplies {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_pagination")
			return
		}
		previewReplies = n
	}
	paragraphHash := strings.TrimSpace(q.Get("paragraphHash"))
	blockID := strings.TrimSpace(q.Get("blockId"))
	if len(paragraphHash) > 128 || len(blockID) > 128 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_paragraph_anchor")
		return
	}
	excludeAnnotations, ok := parseOptionalBool(q.Get("excludeAnnotations"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_pagination")
		return
	}
	var viewerID string
	if viewer != nil {
		viewerID = viewer.AccountID
	}
	rows, total, err := h.Store.List(r.Context(), api.ListQuery{
		TargetType:         targetType,
		TargetRef:          ref,
		VideoRef:           ref,
		UnlockToken:        strings.TrimSpace(q.Get("unlockToken")),
		ViewerAccountID:    viewerID,
		Page:               pg.Page,
		PageSize:           pg.PageSize,
		SortBy:             pg.SortBy,
		SortOrder:          pg.SortOrder,
		AuthorOnly:         authorOnly,
		BlockID:            blockID,
		ParagraphHash:      paragraphHash,
		ExcludeAnnotations: excludeAnnotations,
		PreviewReplies:     previewReplies,
	})
	if err != nil {
		h.writeTargetError(w, r, err, legacyVideoRoute)
		return
	}
	out := make([]CommentData, 0, len(rows))
	for _, row := range rows {
		out = append(out, toCommentData(row))
	}
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) createVideo(w http.ResponseWriter, r *http.Request, p access.Principal) {
	h.createForTarget(w, r, p, api.DefaultTargetType, strings.TrimSpace(r.PathValue("videoRef")), true)
}

func (h Handlers) createPolymorphic(w http.ResponseWriter, r *http.Request, p access.Principal) {
	targetType := strings.ToLower(strings.TrimSpace(r.PathValue("targetType")))
	if !validTargetTypeRe.MatchString(targetType) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_target_type")
		return
	}
	h.createForTarget(w, r, p, targetType, strings.TrimSpace(r.PathValue("targetRef")), false)
}

func (h Handlers) createForTarget(w http.ResponseWriter, r *http.Request, p access.Principal, targetType, ref string, legacyVideoRoute bool) {
	w.Header().Set("Cache-Control", "no-store")
	if ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_ref")
		return
	}
	var in CreateCommentRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	text := strings.TrimSpace(in.Text)
	stickerID := strings.TrimSpace(in.StickerID)
	blockID := strings.TrimSpace(in.BlockID)
	paragraphHash := strings.TrimSpace(in.ParagraphHash)
	quoteExcerpt := strings.TrimSpace(in.QuoteExcerpt)
	if len(in.Images) > maxCommentImages {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.too_many_images")
		return
	}
	images := make([]string, 0, len(in.Images))
	seenImg := make(map[string]struct{}, len(in.Images))
	for _, rawKey := range in.Images {
		key := strings.TrimSpace(rawKey)
		if key == "" || len(key) > 256 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_input")
			return
		}
		if _, dup := seenImg[key]; dup {
			continue
		}
		seenImg[key] = struct{}{}
		images = append(images, key)
	}
	if len(stickerID) > 128 || len(blockID) > 128 || len(paragraphHash) > 128 || utf8.RuneCountInString(quoteExcerpt) > maxQuoteExcerptRunes || utf8.RuneCountInString(text) > maxCommentTextRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_input")
		return
	}
	// Text may be empty only when a sticker or at least one image is attached (#49).
	if text == "" && stickerID == "" && len(images) == 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_input")
		return
	}

	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	saved, err := h.Store.Create(r.Context(), api.CreateInput{
		TargetType:      targetType,
		TargetRef:       ref,
		VideoRef:        ref,
		UnlockToken:     strings.TrimSpace(in.UnlockToken),
		AuthorAccountID: p.AccountID,
		AuthorUID:       p.UID,
		Text:            text,
		ParentCommentID: strings.TrimSpace(in.ParentCommentID),
		Images:          images,
		StickerID:       stickerID,
		MentionUIDs:     in.MentionUIDs,
		BlockID:         blockID,
		ParagraphHash:   paragraphHash,
		QuoteExcerpt:    quoteExcerpt,
		Sage:            in.Sage,
		IPRegion:        h.resolveIPRegion(r),
		Now:             clock.Now(h.Clock).UnixMilli(),
	})
	if err == nil {
		h.Responder.Created(w, r, toCommentData(saved))
		return
	}
	var fdErr *api.FollowDurationError
	switch {
	case errors.As(err, &fdErr):
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteError(h.Responder, w, r, locales.Catalog(), http.StatusForbidden, "comments.follow_duration_required", map[string]any{"days": fdErr.RequiredDays})
	case errors.Is(err, api.ErrCommentsClosed):
		h.writeErr(w, r, http.StatusForbidden, "comments.comments_closed")
	case errors.Is(err, api.ErrFollowersOnly):
		h.writeErr(w, r, http.StatusForbidden, "comments.followers_only")
	case errors.Is(err, api.ErrInvalidSticker):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_sticker")
	case errors.Is(err, api.ErrInvalidParagraphAnchor):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_paragraph_anchor")
	case errors.Is(err, api.ErrParentNotFound):
		h.writeErr(w, r, http.StatusNotFound, "comments.parent_not_found")
	case errors.Is(err, api.ErrInvalidParent):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_parent")
	case errors.Is(err, api.ErrParentTombstoned):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.parent_tombstoned")
	case errors.Is(err, api.ErrParentNotApproved):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.parent_not_approved")
	default:
		h.writeTargetError(w, r, err, legacyVideoRoute)
	}
}

func (h Handlers) writeTargetError(w http.ResponseWriter, r *http.Request, err error, legacyVideoRoute bool) {
	switch {
	case errors.Is(err, api.ErrVideoNotFound):
		if legacyVideoRoute {
			h.writeErr(w, r, http.StatusNotFound, "comments.video_not_found")
		} else {
			h.writeErr(w, r, http.StatusNotFound, "comments.target_not_found")
		}
	case errors.Is(err, api.ErrTargetNotFound):
		h.writeErr(w, r, http.StatusNotFound, "comments.target_not_found")
	case errors.Is(err, api.ErrUnsupportedTargetType):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.unsupported_target_type")
	case errors.Is(err, api.ErrTargetInaccessible):
		h.writeErr(w, r, http.StatusForbidden, "comments.target_inaccessible")
	case errors.Is(err, api.ErrBlocked):
		h.writeErr(w, r, http.StatusForbidden, "comments.blocked")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "comments.forbidden")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "comments.service_unavailable")
	}
}

func (h Handlers) createImageUploadSession(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.PurposeUpload == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "comments.image_upload_unavailable")
		return
	}
	contentType := "image/*"
	if r.Body != nil && r.ContentLength != 0 {
		var in ImageUploadSessionRequest
		if !h.Responder.Decode(w, r, &in) {
			return
		}
		if ct := strings.TrimSpace(in.ContentType); ct != "" {
			if !strings.HasPrefix(ct, "image/") || strings.ContainsAny(ct, " \t\r\n;") || len(ct) > 64 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_input")
				return
			}
			contentType = ct
		}
	} else if r.Body != nil {
		// Drain empty body cleanly; closing an already-empty request body holds no state.
		_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 1))
	}

	release, originOK, allowed, retryAfter := admission.BeginSigningWithRetry(r.Context(), h.Admission, admission.VerifiedUUID(p.AccountID))
	if !originOK {
		h.writeErr(w, r, http.StatusForbidden, "comments.origin_denied")
		return
	}
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	grant, err := h.PurposeUpload.SignDirectUpload(r.Context(), p.AccountID, "comment-image", contentType, commentImageMaxBytes)
	if err != nil || grant.UploadURL == "" || grant.AssetKey == "" {
		h.writeErr(w, r, http.StatusServiceUnavailable, "comments.image_upload_unavailable")
		return
	}
	expiresAt := formatMillis(grant.ExpiresAt)
	if expiresAt == "" {
		expiresAt = clock.Now(h.Clock).UTC().Add(660 * time.Second).Format(time.RFC3339)
	}
	h.Responder.Created(w, r, ImageUploadGrantData{
		AssetKey:  grant.AssetKey,
		UploadURL: grant.UploadURL,
		Method:    grant.Method,
		Headers:   grant.Headers,
		ExpiresAt: expiresAt,
	})
}

func (h Handlers) listReplies(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	commentID := strings.TrimSpace(r.PathValue("commentId"))
	if commentID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_ref")
		return
	}
	q := r.URL.Query()
	pg, errs := transport.ParseCursorPage(q, 20, 100)
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_pagination", errs...)
		return
	}
	var viewerID string
	if viewer != nil {
		viewerID = viewer.AccountID
	}
	type wireReplyCursor struct {
		CreatedAt int64  `json:"t"`
		CommentID string `json:"id"`
	}
	var afterCreatedAt int64
	var afterCommentID string
	if pg.Cursor != "" {
		var cur wireReplyCursor
		if decErr := transport.DecodeCursor(pg.Cursor, &cur); decErr != nil || cur.CommentID == "" {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_cursor")
			return
		}
		afterCreatedAt = cur.CreatedAt
		afterCommentID = cur.CommentID
	}
	rows, nextCur, hasMore, err := h.Store.ListReplies(r.Context(), api.ReplyListQuery{
		RootCommentID:   commentID,
		ViewerAccountID: viewerID,
		UnlockToken:     strings.TrimSpace(q.Get("unlockToken")),
		AfterCreatedAt:  afterCreatedAt,
		AfterCommentID:  afterCommentID,
		Limit:           pg.Limit,
	})
	switch {
	case err == nil:
		out := make([]CommentData, 0, len(rows))
		for _, row := range rows {
			out = append(out, toCommentData(row))
		}
		var nextCursor string
		if hasMore && nextCur != nil && nextCur.CommentID != "" {
			if encoded, encErr := transport.EncodeCursor(wireReplyCursor{CreatedAt: nextCur.CreatedAt, CommentID: nextCur.CommentID}); encErr == nil {
				nextCursor = encoded
			}
		}
		h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
			PageSize:   pg.Limit,
			HasMore:    hasMore,
			NextCursor: nextCursor,
		}})
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "comments.not_found")
	case errors.Is(err, api.ErrNotRootComment):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.not_root_comment")
	default:
		h.writeTargetError(w, r, err, false)
	}
}

func (h Handlers) getThread(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	commentID := strings.TrimSpace(r.PathValue("commentId"))
	if commentID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_ref")
		return
	}
	var viewerID string
	if viewer != nil {
		viewerID = viewer.AccountID
	}
	res, err := h.Store.GetThread(r.Context(), commentID, viewerID, strings.TrimSpace(r.URL.Query().Get("unlockToken")))
	switch {
	case err == nil:
		out := make([]CommentData, 0, len(res.Comments))
		for _, row := range res.Comments {
			out = append(out, toCommentData(row))
		}
		h.Responder.OK(w, r, CommentThreadData{
			FocusCommentID: res.FocusCommentID,
			RootCommentID:  res.RootCommentID,
			Comments:       out,
		})
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "comments.not_found")
	default:
		h.writeTargetError(w, r, err, false)
	}
}

func (h Handlers) deleteOwned(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	commentID := strings.TrimSpace(r.PathValue("commentId"))
	if commentID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_ref")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	err := h.Store.Delete(r.Context(), commentID, p.AccountID, false, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "comments.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "comments.forbidden")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "comments.service_unavailable")
	}
}

func (h Handlers) adminDelete(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	commentID := strings.TrimSpace(r.PathValue("commentId"))
	if commentID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_ref")
		return
	}
	err := h.Store.Delete(r.Context(), commentID, p.AccountID, true, clock.Now(h.Clock).UnixMilli())
	event := audit.Event{Action: audit.Define("comments.admin.delete"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("comment", commentID), Outcome: audit.Succeeded}
	if errors.Is(err, api.ErrNotFound) {
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "comments.not_found")
		return
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "comments.service_unavailable")
		return
	}
	audit.Emit(r.Context(), h.Audit, event)
	h.Responder.NoContent(w, r)
}

func (h Handlers) vote(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	commentID := strings.TrimSpace(r.PathValue("commentId"))
	if commentID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_ref")
		return
	}
	var in VoteCommentRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	dir := strings.TrimSpace(in.Direction)
	if dir != api.VoteUp && dir != api.VoteDown {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_direction")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	res, err := h.Store.Vote(r.Context(), commentID, p.AccountID, dir, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.OK(w, r, CommentVoteData{
			CommentID:   res.CommentID,
			Upvotes:     res.Upvotes,
			Downvotes:   res.Downvotes,
			ViewerVote:  res.ViewerVote,
			AuthorLiked: res.AuthorLiked,
		})
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "comments.not_found")
	case errors.Is(err, api.ErrBlocked):
		h.writeErr(w, r, http.StatusForbidden, "comments.blocked")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "comments.service_unavailable")
	}
}

func (h Handlers) removeVote(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	commentID := strings.TrimSpace(r.PathValue("commentId"))
	if commentID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_ref")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	err := h.Store.RemoveVote(r.Context(), commentID, p.AccountID)
	switch {
	case err == nil:
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "comments.not_found")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "comments.service_unavailable")
	}
}

func (h Handlers) pin(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	commentID := strings.TrimSpace(r.PathValue("commentId"))
	if commentID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_ref")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	isAdmin := h.isCommentAdmin(r.Context(), p)
	saved, err := h.Store.Pin(r.Context(), commentID, p.AccountID, isAdmin, clock.Now(h.Clock).UnixMilli())
	event := audit.Event{Action: audit.Define("comments.moderate.pin"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("comment", commentID), Outcome: audit.Succeeded}
	switch {
	case err == nil:
		audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, toCommentData(saved))
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "comments.not_found")
	case errors.Is(err, api.ErrForbidden):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusForbidden, "comments.forbidden")
	case errors.Is(err, api.ErrNotRootComment):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.not_root_comment")
	case errors.Is(err, api.ErrCannotModerate):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.cannot_moderate")
	default:
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "comments.service_unavailable")
	}
}

func (h Handlers) unpin(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	commentID := strings.TrimSpace(r.PathValue("commentId"))
	if commentID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_ref")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	isAdmin := h.isCommentAdmin(r.Context(), p)
	err := h.Store.Unpin(r.Context(), commentID, p.AccountID, isAdmin, clock.Now(h.Clock).UnixMilli())
	event := audit.Event{Action: audit.Define("comments.moderate.unpin"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("comment", commentID), Outcome: audit.Succeeded}
	switch {
	case err == nil:
		audit.Emit(r.Context(), h.Audit, event)
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "comments.not_found")
	case errors.Is(err, api.ErrForbidden):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusForbidden, "comments.forbidden")
	default:
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "comments.service_unavailable")
	}
}

func (h Handlers) feature(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	commentID := strings.TrimSpace(r.PathValue("commentId"))
	if commentID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_ref")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	isAdmin := h.isCommentAdmin(r.Context(), p)
	saved, err := h.Store.Feature(r.Context(), commentID, p.AccountID, isAdmin, clock.Now(h.Clock).UnixMilli())
	event := audit.Event{Action: audit.Define("comments.moderate.feature"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("comment", commentID), Outcome: audit.Succeeded}
	switch {
	case err == nil:
		audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, toCommentData(saved))
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "comments.not_found")
	case errors.Is(err, api.ErrForbidden):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusForbidden, "comments.forbidden")
	case errors.Is(err, api.ErrCannotModerate):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.cannot_moderate")
	default:
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "comments.service_unavailable")
	}
}

func (h Handlers) unfeature(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	commentID := strings.TrimSpace(r.PathValue("commentId"))
	if commentID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_ref")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	isAdmin := h.isCommentAdmin(r.Context(), p)
	err := h.Store.Unfeature(r.Context(), commentID, p.AccountID, isAdmin, clock.Now(h.Clock).UnixMilli())
	event := audit.Event{Action: audit.Define("comments.moderate.unfeature"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("comment", commentID), Outcome: audit.Succeeded}
	switch {
	case err == nil:
		audit.Emit(r.Context(), h.Audit, event)
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "comments.not_found")
	case errors.Is(err, api.ErrForbidden):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusForbidden, "comments.forbidden")
	default:
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "comments.service_unavailable")
	}
}

func (h Handlers) listPending(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	targetType := strings.ToLower(strings.TrimSpace(r.PathValue("targetType")))
	if !validTargetTypeRe.MatchString(targetType) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_target_type")
		return
	}
	ref := strings.TrimSpace(r.PathValue("targetRef"))
	if ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_ref")
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"createdAt"}, "createdAt", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_pagination", errs...)
		return
	}
	isAdmin := h.isCommentAdmin(r.Context(), p)
	rows, total, err := h.Store.ListPending(r.Context(), api.PendingListQuery{
		TargetType:     targetType,
		TargetRef:      ref,
		UnlockToken:    strings.TrimSpace(r.URL.Query().Get("unlockToken")),
		ActorAccountID: p.AccountID,
		IsAdmin:        isAdmin,
		Page:           pg.Page,
		PageSize:       pg.PageSize,
	})
	if err != nil {
		h.writeTargetError(w, r, err, false)
		return
	}
	out := make([]CommentData, 0, len(rows))
	for _, row := range rows {
		out = append(out, toCommentData(row))
	}
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) approve(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	commentID := strings.TrimSpace(r.PathValue("commentId"))
	if commentID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_ref")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	isAdmin := h.isCommentAdmin(r.Context(), p)
	saved, err := h.Store.Approve(r.Context(), commentID, p.AccountID, isAdmin, clock.Now(h.Clock).UnixMilli())
	event := audit.Event{Action: audit.Define("comments.moderate.approve"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("comment", commentID), Outcome: audit.Succeeded}
	switch {
	case err == nil:
		audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, toCommentData(saved))
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "comments.not_found")
	case errors.Is(err, api.ErrForbidden):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusForbidden, "comments.forbidden")
	case errors.Is(err, api.ErrNotPending):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "comments.not_pending")
	default:
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "comments.service_unavailable")
	}
}

func (h Handlers) reject(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	commentID := strings.TrimSpace(r.PathValue("commentId"))
	if commentID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_ref")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	isAdmin := h.isCommentAdmin(r.Context(), p)
	err := h.Store.Reject(r.Context(), commentID, p.AccountID, isAdmin, clock.Now(h.Clock).UnixMilli())
	event := audit.Event{Action: audit.Define("comments.moderate.reject"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("comment", commentID), Outcome: audit.Succeeded}
	switch {
	case err == nil:
		audit.Emit(r.Context(), h.Audit, event)
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "comments.not_found")
	case errors.Is(err, api.ErrForbidden):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusForbidden, "comments.forbidden")
	case errors.Is(err, api.ErrNotPending):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "comments.not_pending")
	default:
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "comments.service_unavailable")
	}
}

func (h Handlers) paragraphCounts(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	targetType := strings.ToLower(strings.TrimSpace(r.PathValue("targetType")))
	if !validTargetTypeRe.MatchString(targetType) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_target_type")
		return
	}
	ref := strings.TrimSpace(r.PathValue("targetRef"))
	if ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_ref")
		return
	}
	var viewerID string
	if viewer != nil {
		viewerID = viewer.AccountID
	}
	res, err := h.Store.ParagraphCounts(r.Context(), targetType, ref, viewerID, strings.TrimSpace(r.URL.Query().Get("unlockToken")))
	if err != nil {
		h.writeTargetError(w, r, err, false)
		return
	}
	counts := res.Counts
	if counts == nil {
		counts = map[string]int64{}
	}
	h.Responder.OK(w, r, ParagraphCountsData{
		TargetType: res.TargetType,
		TargetID:   res.TargetID,
		Counts:     counts,
	})
}

func (h Handlers) blockCounts(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	targetType := strings.ToLower(strings.TrimSpace(r.PathValue("targetType")))
	if !validTargetTypeRe.MatchString(targetType) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_target_type")
		return
	}
	ref := strings.TrimSpace(r.PathValue("targetRef"))
	if ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_ref")
		return
	}
	var viewerID string
	if viewer != nil {
		viewerID = viewer.AccountID
	}
	res, err := h.Store.BlockCounts(r.Context(), targetType, ref, viewerID, strings.TrimSpace(r.URL.Query().Get("unlockToken")))
	if err != nil {
		h.writeTargetError(w, r, err, false)
		return
	}
	counts := res.Counts
	if counts == nil {
		counts = map[string]int64{}
	}
	h.Responder.OK(w, r, ParagraphCountsData{
		TargetType: res.TargetType,
		TargetID:   res.TargetID,
		Counts:     counts,
	})
}
