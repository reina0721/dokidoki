package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
)

type adminCommentStore interface {
	ListAdmin(ctx context.Context, q api.AdminListQuery) ([]api.Comment, int64, error)
	BatchDeleteAdmin(ctx context.Context, ids []string, actorAccountID string, now int64) (api.AdminBatchDeleteResult, error)
}

type AdminBatchDeleteCommentsRequest struct {
	CommentIDs []string `json:"commentIds"`
}

type AdminBatchDeleteCommentsData struct {
	RequestedCount int      `json:"requestedCount"`
	DeletedCount   int      `json:"deletedCount"`
	NotFoundIDs    []string `json:"notFoundIds"`
}

func (h Handlers) adminListComments(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	as, ok := h.Store.(adminCommentStore)
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "comments.service_unavailable")
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_pagination", errs...)
		return
	}
	q := r.URL.Query()
	targetType := strings.ToLower(strings.TrimSpace(q.Get("targetType")))
	if targetType != "" && targetType != "all" && !validTargetTypeRe.MatchString(targetType) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_target_type")
		return
	}
	status := strings.ToLower(strings.TrimSpace(q.Get("status")))
	switch status {
	case "", "all", api.ModerationApproved, api.ModerationPending, api.ModerationRejected:
	default:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_input")
		return
	}
	var authorUID *int64
	if raw := strings.TrimSpace(q.Get("authorUid")); raw != "" {
		uid, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || uid <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_input")
			return
		}
		authorUID = &uid
	}
	keyword := strings.TrimSpace(q.Get("q"))
	if utf8.RuneCountInString(keyword) > 120 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_input")
		return
	}
	includeTombstoned, validBool := parseOptionalBool(q.Get("includeTombstoned"))
	if !validBool {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_input")
		return
	}

	rows, total, err := as.ListAdmin(r.Context(), api.AdminListQuery{
		Query:             keyword,
		TargetType:        targetType,
		TargetID:          strings.TrimSpace(q.Get("targetId")),
		AuthorUID:         authorUID,
		Status:            status,
		IncludeTombstoned: includeTombstoned,
		Page:              pg.Page,
		PageSize:          pg.PageSize,
	})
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

func (h Handlers) adminBatchDeleteComments(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	as, ok := h.Store.(adminCommentStore)
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "comments.service_unavailable")
		return
	}
	var in AdminBatchDeleteCommentsRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if len(in.CommentIDs) == 0 || len(in.CommentIDs) > 100 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "comments.invalid_input")
		return
	}
	res, err := as.BatchDeleteAdmin(r.Context(), in.CommentIDs, p.AccountID, clock.Now(h.Clock).UnixMilli())
	event := audit.Event{
		Action:  audit.Define("comments.admin.batch_delete"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("comment_batch", strconv.Itoa(res.RequestedCount)),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "comments.service_unavailable")
		return
	}
	audit.Emit(r.Context(), h.Audit, event)
	h.Responder.OK(w, r, AdminBatchDeleteCommentsData{
		RequestedCount: res.RequestedCount,
		DeletedCount:   res.DeletedCount,
		NotFoundIDs:    res.NotFoundIDs,
	})
}
