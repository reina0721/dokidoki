package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/locales"
)

type Guard interface {
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

type CoverSigner interface {
	GroupCover(ctx context.Context, owner string) (url, assetKey string, err error)
}

type Handlers struct {
	Store     api.Repository
	Covers    CoverSigner
	Guard     Guard
	Responder transport.Responder
	Audit     audit.Recorder
	Admission admission.Policy
	Clock     clock.Source
}

func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodGet, Path: "/api/v1/me/feed-groups", Handle: h.Guard.RequireSession(h.list)},
		{Method: http.MethodPost, Path: "/api/v1/me/feed-groups", Handle: h.Guard.RequireActiveSession(h.create)},
		{Method: http.MethodPatch, Path: "/api/v1/me/feed-groups/{groupId}", Handle: h.Guard.RequireActiveSession(h.update)},
		{Method: http.MethodDelete, Path: "/api/v1/me/feed-groups/{groupId}", Handle: h.Guard.RequireSession(h.deleteOwned)},
		{Method: http.MethodPost, Path: "/api/v1/me/feed-groups/{groupId}/members", Handle: h.Guard.RequireActiveSession(h.addMembers)},
		{Method: http.MethodDelete, Path: "/api/v1/me/feed-groups/{groupId}/members/{uid}", Handle: h.Guard.RequireSession(h.removeMember)},
		{Method: http.MethodPost, Path: "/api/v1/feed-groups/cover-upload-sessions", Handle: h.Guard.RequireActiveSession(h.coverUpload)},
		{Method: http.MethodGet, Path: "/api/v1/admin/feed-groups/pending", Permission: "admin.feed_groups.write", Handle: h.Guard.RequirePermission("admin.feed_groups.write", h.adminListPending)},
		{Method: http.MethodPost, Path: "/api/v1/admin/feed-groups/{groupId}/approve", Permission: "admin.feed_groups.write", Handle: h.Guard.RequirePermission("admin.feed_groups.write", h.adminApprove)},
		{Method: http.MethodPost, Path: "/api/v1/admin/feed-groups/{groupId}/reject", Permission: "admin.feed_groups.write", Handle: h.Guard.RequirePermission("admin.feed_groups.write", h.adminReject)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/feed-groups/{groupId}", Permission: "admin.feed_groups.write", Handle: h.Guard.RequirePermission("admin.feed_groups.write", h.adminDelete)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "feedgroups"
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

func (h Handlers) list(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "feedgroups.invalid_pagination", errs...)
		return
	}
	rows, total, err := h.Store.List(r.Context(), api.ListQuery{
		OwnerAccountID: p.AccountID,
		Page:           pg.Page,
		PageSize:       pg.PageSize,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "feedgroups.service_unavailable")
		return
	}
	out := make([]GroupData, 0, len(rows))
	for _, row := range rows {
		out = append(out, toGroupData(row))
	}
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) create(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in CreateGroupRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	name := strings.TrimSpace(in.Name)
	cover := strings.TrimSpace(in.Cover)
	if name == "" || utf8.RuneCountInString(name) > 40 || utf8.RuneCountInString(cover) > 256 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "feedgroups.invalid_input")
		return
	}
	for _, uid := range in.MemberUIDs {
		if uid <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "feedgroups.invalid_uid")
			return
		}
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "feedgroups.rate_limited", nil)
		return
	}
	defer release()
	saved, err := h.Store.Create(r.Context(), api.CreateInput{
		OwnerAccountID: p.AccountID,
		Name:           name,
		Cover:          cover,
		MemberUIDs:     in.MemberUIDs,
		Now:            clock.Now(h.Clock).UnixMilli(),
	})
	switch {
	case err == nil:
		h.Responder.Created(w, r, toGroupData(saved))
	case errors.Is(err, api.ErrMembers):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "feedgroups.invalid_members")
	case errors.Is(err, api.ErrBlocked):
		h.writeErr(w, r, http.StatusForbidden, "feedgroups.member_blocked")
	case errors.Is(err, api.ErrCapacity):
		h.writeErr(w, r, http.StatusConflict, "feedgroups.capacity_exceeded")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "feedgroups.service_unavailable")
	}
}

func (h Handlers) update(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	groupID := strings.TrimSpace(r.PathValue("groupId"))
	if groupID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "feedgroups.invalid_input")
		return
	}
	var in UpdateGroupRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	patch := api.UpdateInput{
		GroupID:        groupID,
		OwnerAccountID: p.AccountID,
		Now:            clock.Now(h.Clock).UnixMilli(),
	}
	if in.Name.Set {
		if in.Name.Null {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "feedgroups.invalid_input")
			return
		}
		n := strings.TrimSpace(in.Name.Value)
		if n == "" || utf8.RuneCountInString(n) > 40 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "feedgroups.invalid_input")
			return
		}
		patch.Name = &n
	}
	if in.Cover.Set {
		c := ""
		if !in.Cover.Null {
			c = strings.TrimSpace(in.Cover.Value)
			if utf8.RuneCountInString(c) > 256 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "feedgroups.invalid_input")
				return
			}
		}
		patch.Cover = &c
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "feedgroups.rate_limited", nil)
		return
	}
	defer release()
	saved, err := h.Store.Update(r.Context(), patch)
	switch {
	case err == nil:
		h.Responder.OK(w, r, toGroupData(saved))
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "feedgroups.not_found")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "feedgroups.service_unavailable")
	}
}

func (h Handlers) deleteOwned(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	groupID := strings.TrimSpace(r.PathValue("groupId"))
	if groupID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "feedgroups.invalid_input")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "feedgroups.rate_limited", nil)
		return
	}
	defer release()
	err := h.Store.DeleteOwned(r.Context(), p.AccountID, groupID)
	switch {
	case err == nil:
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "feedgroups.not_found")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "feedgroups.service_unavailable")
	}
}

func (h Handlers) addMembers(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	groupID := strings.TrimSpace(r.PathValue("groupId"))
	if groupID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "feedgroups.invalid_input")
		return
	}
	var in AddMembersRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if len(in.UIDs) == 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "feedgroups.invalid_input")
		return
	}
	for _, uid := range in.UIDs {
		if uid <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "feedgroups.invalid_uid")
			return
		}
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "feedgroups.rate_limited", nil)
		return
	}
	defer release()
	saved, err := h.Store.AddMembers(r.Context(), p.AccountID, groupID, in.UIDs, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.OK(w, r, toGroupData(saved))
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "feedgroups.not_found")
	case errors.Is(err, api.ErrMembers):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "feedgroups.invalid_members")
	case errors.Is(err, api.ErrBlocked):
		h.writeErr(w, r, http.StatusForbidden, "feedgroups.member_blocked")
	case errors.Is(err, api.ErrCapacity):
		h.writeErr(w, r, http.StatusConflict, "feedgroups.capacity_exceeded")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "feedgroups.service_unavailable")
	}
}

func (h Handlers) removeMember(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	groupID := strings.TrimSpace(r.PathValue("groupId"))
	uid, err := strconv.ParseInt(r.PathValue("uid"), 10, 64)
	if groupID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "feedgroups.invalid_input")
		return
	}
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "feedgroups.invalid_uid")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "feedgroups.rate_limited", nil)
		return
	}
	defer release()
	err = h.Store.RemoveMember(r.Context(), p.AccountID, groupID, uid, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "feedgroups.not_found")
	case errors.Is(err, api.ErrMembers):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "feedgroups.invalid_members")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "feedgroups.service_unavailable")
	}
}

func (h Handlers) coverUpload(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Covers == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "feedgroups.cover_upload_unavailable")
		return
	}
	release, originOK, allowed, retryAfter := admission.BeginSigningWithRetry(r.Context(), h.Admission, admission.VerifiedUUID(p.AccountID))
	if !originOK {
		h.writeErr(w, r, http.StatusForbidden, "feedgroups.origin_denied")
		return
	}
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "feedgroups.rate_limited", nil)
		return
	}
	defer release()
	url, key, err := h.Covers.GroupCover(r.Context(), p.AccountID)
	if err != nil || url == "" || key == "" {
		h.writeErr(w, r, http.StatusServiceUnavailable, "feedgroups.cover_upload_unavailable")
		return
	}
	expires := clock.Now(h.Clock).UTC().Add(660 * time.Second).Format(time.RFC3339)
	h.Responder.Created(w, r, UploadGrantData{UploadURL: url, AssetKey: key, ExpiresAt: expires})
}

func (h Handlers) adminListPending(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "feedgroups.invalid_pagination", errs...)
		return
	}
	rows, total, err := h.Store.ListPending(r.Context(), pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "feedgroups.service_unavailable")
		return
	}
	out := make([]GroupData, 0, len(rows))
	for _, row := range rows {
		out = append(out, toGroupData(row))
	}
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) adminApprove(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	groupID := strings.TrimSpace(r.PathValue("groupId"))
	if groupID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "feedgroups.invalid_input")
		return
	}
	err := h.Store.AdminApprove(r.Context(), groupID, clock.Now(h.Clock).UnixMilli())
	event := audit.Event{Action: audit.Define("feedgroups.admin.approve"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("feed_group", groupID), Outcome: audit.Succeeded}
	if errors.Is(err, api.ErrNotFound) {
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "feedgroups.not_found")
		return
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "feedgroups.service_unavailable")
		return
	}
	audit.Emit(r.Context(), h.Audit, event)
	h.Responder.OK(w, r, ApprovalData{GroupID: groupID, Approved: true})
}

func (h Handlers) adminReject(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	groupID := strings.TrimSpace(r.PathValue("groupId"))
	if groupID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "feedgroups.invalid_input")
		return
	}
	var in AdminRejectGroupRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !h.Responder.Decode(w, r, &in) {
			return
		}
	}
	if utf8.RuneCountInString(strings.TrimSpace(in.Reason)) > 500 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "feedgroups.invalid_input")
		return
	}
	clearCover := true
	if in.ClearCover != nil {
		clearCover = *in.ClearCover
	}
	resetName := false
	if in.ResetName != nil {
		resetName = *in.ResetName
	}
	if in.ClearCover != nil && in.ResetName != nil && !clearCover && !resetName {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "feedgroups.invalid_input")
		return
	}
	saved, err := h.Store.AdminReject(r.Context(), api.AdminRejectInput{
		GroupID:    groupID,
		ClearCover: clearCover,
		ResetName:  resetName,
		Now:        clock.Now(h.Clock).UnixMilli(),
	})
	event := audit.Event{Action: audit.Define("feedgroups.admin.reject"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("feed_group", groupID), Outcome: audit.Succeeded}
	if errors.Is(err, api.ErrNotFound) {
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "feedgroups.not_found")
		return
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "feedgroups.service_unavailable")
		return
	}
	audit.Emit(r.Context(), h.Audit, event)
	h.Responder.OK(w, r, toGroupData(saved))
}

func (h Handlers) adminDelete(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	groupID := strings.TrimSpace(r.PathValue("groupId"))
	if groupID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "feedgroups.invalid_input")
		return
	}
	err := h.Store.AdminDelete(r.Context(), groupID)
	event := audit.Event{Action: audit.Define("feedgroups.admin.delete"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("feed_group", groupID), Outcome: audit.Succeeded}
	if errors.Is(err, api.ErrNotFound) {
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "feedgroups.not_found")
		return
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "feedgroups.service_unavailable")
		return
	}
	audit.Emit(r.Context(), h.Audit, event)
	h.Responder.NoContent(w, r)
}
