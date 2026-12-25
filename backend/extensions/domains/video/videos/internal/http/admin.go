package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
)

type adminVideoStore interface {
	ListAdmin(ctx context.Context, q api.AdminListQuery) ([]api.Video, int64, error)
	AdminUpdate(ctx context.Context, in api.AdminUpdateInput) (api.Video, error)
}

type AdminUpdateVideoRequest struct {
	Status            *string           `json:"status,omitempty"`
	RejectReason      *string           `json:"rejectReason,omitempty"`
	Partition         *string           `json:"partition,omitempty"`
	SubPartition      *string           `json:"subPartition,omitempty"`
	Category          *string           `json:"category,omitempty"`
	Visibility        *string           `json:"visibility,omitempty"`
	AgeRating         *string           `json:"ageRating,omitempty"`
	YouthPoolApproved *bool             `json:"youthPoolApproved,omitempty"`
	CommentPolicy     *CommentPolicyDTO `json:"commentPolicy,omitempty"`
}

type AdminBatchModerateRequest struct {
	Action     string   `json:"action"`
	VideoUUIDs []string `json:"videoUuids"`
	Reason     string   `json:"reason,omitempty"`
}

type AdminBatchModerateFailure struct {
	VideoUUID string `json:"videoUuid"`
	Code      string `json:"code"`
}

type AdminBatchModerateResult struct {
	Action         string                      `json:"action"`
	RequestedCount int                         `json:"requestedCount"`
	SucceededCount int                         `json:"succeededCount"`
	FailedCount    int                         `json:"failedCount"`
	Failures       []AdminBatchModerateFailure `json:"failures"`
}

func (h Handlers) adminListVideos(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	as, ok := h.Store.(adminVideoStore)
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
		return
	}
	pg, errs := transport.ParseOffsetPage(
		r.URL.Query(),
		20,
		100,
		[]string{"updatedAt", "uploadedAt", "watchedCount"},
		"updatedAt",
		"desc",
	)
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_pagination", errs...)
		return
	}
	q := r.URL.Query()
	var authorUID *int64
	if raw := strings.TrimSpace(q.Get("authorUid")); raw != "" {
		uid, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || uid <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
			return
		}
		authorUID = &uid
	}
	keyword := strings.TrimSpace(q.Get("q"))
	if utf8.RuneCountInString(keyword) > 120 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}

	rows, total, err := as.ListAdmin(r.Context(), api.AdminListQuery{
		Status:     strings.TrimSpace(q.Get("status")),
		Visibility: strings.TrimSpace(q.Get("visibility")),
		Format:     strings.TrimSpace(q.Get("format")),
		Partition:  strings.TrimSpace(q.Get("partition")),
		AgeRating:  strings.TrimSpace(q.Get("ageRating")),
		AuthorUID:  authorUID,
		Query:      keyword,
		SortBy:     pg.SortBy,
		SortOrder:  pg.SortOrder,
		Page:       pg.Page,
		PageSize:   pg.PageSize,
	})
	if errors.Is(err, api.ErrInvalidInput) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
		return
	}
	out := hydrateVideoList(r.Context(), rows, h.Profiles, h.Disclosures)
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) adminGetVideo(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	if ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_ref")
		return
	}
	v, err := h.Store.GetByRef(r.Context(), ref, true)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "videos.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
		return
	}
	hydrated := hydrateVideoList(r.Context(), []api.Video{v}, h.Profiles, h.Disclosures)
	if len(hydrated) == 0 {
		h.writeErr(w, r, http.StatusNotFound, "videos.not_found")
		return
	}
	h.Responder.OK(w, r, hydrated[0])
}

func (h Handlers) adminUpdateVideo(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	as, ok := h.Store.(adminVideoStore)
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
		return
	}
	vidUUID := strings.TrimSpace(r.PathValue("videoUuid"))
	if vidUUID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_ref")
		return
	}
	var in AdminUpdateVideoRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if in.RejectReason != nil && utf8.RuneCountInString(strings.TrimSpace(*in.RejectReason)) > 500 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}
	var cp *api.CommentPolicy
	if in.CommentPolicy != nil {
		cp = &api.CommentPolicy{
			Mode:          in.CommentPolicy.Mode,
			MinFollowDays: in.CommentPolicy.MinFollowDays,
		}
	}
	updated, err := as.AdminUpdate(r.Context(), api.AdminUpdateInput{
		VideoUUID:         vidUUID,
		Status:            in.Status,
		RejectReason:      in.RejectReason,
		Partition:         in.Partition,
		SubPartition:      in.SubPartition,
		Category:          in.Category,
		Visibility:        in.Visibility,
		AgeRating:         in.AgeRating,
		YouthPoolApproved: in.YouthPoolApproved,
		CommentPolicy:     cp,
		EditorID:          p.AccountID,
		Now:               clock.Now(h.Clock).UnixMilli(),
	})
	event := audit.Event{
		Action:  audit.Define("videos.admin.update"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("video", vidUUID),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		audit.Emit(r.Context(), h.Audit, event)
		hydrated := hydrateVideoList(r.Context(), []api.Video{updated}, h.Profiles, h.Disclosures)
		if len(hydrated) > 0 {
			h.Responder.OK(w, r, hydrated[0])
		} else {
			h.Responder.OK(w, r, toVideoData(updated, nil))
		}
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "videos.not_found")
	case errors.Is(err, api.ErrInvalidInput):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
	default:
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
	}
}

func (h Handlers) adminBatchModerate(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in AdminBatchModerateRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	action := strings.ToLower(strings.TrimSpace(in.Action))
	if action != "approve" && action != "reject" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}
	reason := strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(reason) > 500 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}
	seen := make(map[string]struct{}, len(in.VideoUUIDs))
	uuids := make([]string, 0, len(in.VideoUUIDs))
	for _, raw := range in.VideoUUIDs {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		uuids = append(uuids, id)
	}
	if len(uuids) == 0 || len(uuids) > 50 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}

	now := clock.Now(h.Clock).UnixMilli()
	failures := make([]AdminBatchModerateFailure, 0)
	succeeded := 0
	for _, id := range uuids {
		var err error
		if action == "approve" {
			_, err = h.Store.ApproveDraft(r.Context(), api.ApproveInput{
				VideoUUID: id,
				EditorID:  p.AccountID,
				Now:       now,
			})
		} else {
			_, err = h.Store.RejectDraft(r.Context(), api.RejectInput{
				VideoUUID: id,
				Reason:    reason,
				EditorID:  p.AccountID,
				Now:       now,
			})
		}
		if err == nil {
			succeeded++
			continue
		}
		code := "videos.service_unavailable"
		switch {
		case errors.Is(err, api.ErrNotFound):
			code = "videos.not_found"
		case errors.Is(err, api.ErrAlreadyPublished):
			code = "videos.already_published"
		case errors.Is(err, api.ErrInvalidState):
			code = "videos.invalid_state"
		}
		failures = append(failures, AdminBatchModerateFailure{VideoUUID: id, Code: code})
	}

	audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  audit.Define("videos.admin.batch_moderate"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("video_batch", action),
		Outcome: audit.Succeeded,
	})
	h.Responder.OK(w, r, AdminBatchModerateResult{
		Action:         action,
		RequestedCount: len(uuids),
		SucceededCount: succeeded,
		FailedCount:    len(failures),
		Failures:       failures,
	})
}
