package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/locales"
)

type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

type Handlers struct {
	Store     api.Store
	Guard     Guard
	Responder transport.Responder
	Audit     audit.Recorder
	Admission admission.Policy
	Clock     clock.Source
}

func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodGet, Path: "/api/v1/videos/{videoRef}/comments", Handle: h.Guard.Optional(h.list)},
		{Method: http.MethodPost, Path: "/api/v1/videos/{videoRef}/comments", Handle: h.Guard.RequireActiveSession(h.create)},
		{Method: http.MethodDelete, Path: "/api/v1/comments/{commentId}", Handle: h.Guard.RequireSession(h.deleteOwned)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/comments/{commentId}", Permission: "admin.comments.moderate", Handle: h.Guard.RequirePermission("admin.comments.moderate", h.adminDelete)},
		{Method: http.MethodPut, Path: "/api/v1/comments/{commentId}/vote", Handle: h.Guard.RequireActiveSession(h.vote)},
		{Method: http.MethodDelete, Path: "/api/v1/comments/{commentId}/vote", Handle: h.Guard.RequireSession(h.removeVote)},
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

func (h Handlers) list(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	if ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_ref")
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"floor", "createdAt"}, "floor", "asc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_pagination", errs...)
		return
	}
	var viewerID string
	if viewer != nil {
		viewerID = viewer.AccountID
	}
	rows, total, err := h.Store.List(r.Context(), api.ListQuery{
		VideoRef:        ref,
		ViewerAccountID: viewerID,
		Page:            pg.Page,
		PageSize:        pg.PageSize,
		SortBy:          pg.SortBy,
		SortOrder:       pg.SortOrder,
	})
	if errors.Is(err, api.ErrVideoNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "comments.video_not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "comments.service_unavailable")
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

func (h Handlers) create(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	if ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_ref")
		return
	}
	var in CreateCommentRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	text := strings.TrimSpace(in.Text)
	if text == "" || utf8.RuneCountInString(text) > 2000 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_input")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "comments.rate_limited", nil)
		return
	}
	defer release()
	saved, err := h.Store.Create(r.Context(), api.CreateInput{
		VideoRef:        ref,
		AuthorAccountID: p.AccountID,
		AuthorUID:       p.UID,
		Text:            text,
		Now:             clock.Now(h.Clock).UnixMilli(),
	})
	switch {
	case err == nil:
		h.Responder.Created(w, r, toCommentData(saved))
	case errors.Is(err, api.ErrVideoNotFound):
		h.writeErr(w, r, http.StatusNotFound, "comments.video_not_found")
	case errors.Is(err, api.ErrBlocked):
		h.writeErr(w, r, http.StatusForbidden, "comments.blocked")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "comments.service_unavailable")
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
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "comments.rate_limited", nil)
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
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "comments.rate_limited", nil)
		return
	}
	defer release()
	res, err := h.Store.Vote(r.Context(), commentID, p.AccountID, dir, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.OK(w, r, CommentVoteData{CommentID: res.CommentID, Upvotes: res.Upvotes, Downvotes: res.Downvotes, ViewerVote: res.ViewerVote})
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
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "comments.rate_limited", nil)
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
