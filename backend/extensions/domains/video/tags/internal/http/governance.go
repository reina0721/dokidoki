package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
)

func (h Handlers) adminAddParent(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	tagID, ok := parsePositiveTagID(r.PathValue("tagId"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_id")
		return
	}
	parentID, ok := parsePositiveTagID(r.PathValue("parentTagId"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_id")
		return
	}
	cfg := h.settings(r.Context())
	updated, err := h.Store.AddParent(r.Context(), tagID, parentID, cfg.MaxParentDepth, cfg.MaxParentsPerTag, h.nowMillis())
	event := audit.Event{
		Action:  audit.Define("tags.admin.parent.add"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("video_tag", strconv.FormatInt(tagID, 10)),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, toTagData(updated))
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "tags.not_found")
	case errors.Is(err, api.ErrMerged):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "tags.tag_merged")
	case errors.Is(err, api.ErrCycle):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "tags.hierarchy_cycle")
	case errors.Is(err, api.ErrDepthExceeded):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.parent_depth_exceeded")
	case errors.Is(err, api.ErrParentLimitReached):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "tags.parent_limit_reached")
	default:
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
	}
}

func (h Handlers) adminRemoveParent(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	tagID, ok := parsePositiveTagID(r.PathValue("tagId"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_id")
		return
	}
	parentID, ok := parsePositiveTagID(r.PathValue("parentTagId"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_id")
		return
	}
	updated, err := h.Store.RemoveParent(r.Context(), tagID, parentID, h.nowMillis())
	event := audit.Event{
		Action:  audit.Define("tags.admin.parent.remove"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("video_tag", strconv.FormatInt(tagID, 10)),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, toTagData(updated))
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

func (h Handlers) adminMergeTag(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	sourceID, ok := parsePositiveTagID(r.PathValue("tagId"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_id")
		return
	}
	var in MergeTagRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if in.TargetTagID <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_id")
		return
	}
	res, err := h.Store.MergeTag(r.Context(), sourceID, in.TargetTagID, h.nowMillis())
	event := audit.Event{
		Action:  audit.Define("tags.admin.merge"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("video_tag", strconv.FormatInt(sourceID, 10)),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, MergeTagResultDTO{
			SourceTagID:         res.SourceTagID,
			CanonicalTagID:      res.CanonicalTagID,
			RepointedAliasCount: res.RepointedAliasCount,
			MovedSubscribers:    res.MovedSubscribers,
		})
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "tags.not_found")
	case errors.Is(err, api.ErrCycle):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "tags.hierarchy_cycle")
	default:
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
	}
}

func (h Handlers) adminUnmergeTag(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	tagID, ok := parsePositiveTagID(r.PathValue("tagId"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_id")
		return
	}
	updated, err := h.Store.UnmergeTag(r.Context(), tagID, h.nowMillis())
	event := audit.Event{
		Action:  audit.Define("tags.admin.unmerge"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("video_tag", strconv.FormatInt(tagID, 10)),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, toTagData(updated))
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

func (h Handlers) adminLockTag(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	tagID, ok := parsePositiveTagID(r.PathValue("tagId"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_id")
		return
	}
	var in LockTagRequest
	if r.Body != nil {
		raw, err := io.ReadAll(io.LimitReader(r.Body, 64*1024+1))
		if err != nil || len(raw) > 64*1024 {
			h.writeErr(w, r, http.StatusBadRequest, "tags.invalid_input")
			return
		}
		if len(strings.TrimSpace(string(raw))) > 0 {
			dec := json.NewDecoder(strings.NewReader(string(raw)))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&in); err != nil || dec.More() {
				h.writeErr(w, r, http.StatusBadRequest, "tags.invalid_input")
				return
			}
		}
	}
	reason := strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(reason) > maxLockReasonRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_input")
		return
	}
	updated, err := h.Store.LockTag(r.Context(), api.LockInput{
		TagID:          tagID,
		Reason:         reason,
		ActorAccountID: p.AccountID,
		Now:            h.nowMillis(),
	})
	event := audit.Event{
		Action:  audit.Define("tags.admin.lock"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("video_tag", strconv.FormatInt(tagID, 10)),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, toTagData(updated))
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

func (h Handlers) adminUnlockTag(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	tagID, ok := parsePositiveTagID(r.PathValue("tagId"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_id")
		return
	}
	updated, err := h.Store.UnlockTag(r.Context(), tagID, h.nowMillis())
	event := audit.Event{
		Action:  audit.Define("tags.admin.unlock"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("video_tag", strconv.FormatInt(tagID, 10)),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, toTagData(updated))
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

func (h Handlers) adminSetFeatured(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	tagID, ok := parsePositiveTagID(r.PathValue("tagId"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_id")
		return
	}
	var in SetFeaturedWorksRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	cfg := h.settings(r.Context())
	if len(in.Works) > cfg.MaxFeaturedWorksPerTag {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.featured_limit_reached")
		return
	}

	type workKey struct {
		kind string
		id   string
	}
	seen := make(map[workKey]bool, len(in.Works))
	works := make([]api.TagFeaturedWork, 0, len(in.Works))
	now := h.nowMillis()
	for idx, raw := range in.Works {
		kind := strings.ToLower(strings.TrimSpace(raw.Kind))
		workID := strings.TrimSpace(raw.ID)
		if !validWorkKindRe.MatchString(kind) || workID == "" || utf8.RuneCountInString(workID) > maxWorkIDRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_input")
			return
		}
		k := workKey{kind: kind, id: workID}
		if seen[k] {
			continue
		}
		seen[k] = true
		order := raw.Order
		if order == 0 {
			order = idx + 1
		}
		works = append(works, api.TagFeaturedWork{
			Kind:    kind,
			ID:      workID,
			Order:   order,
			AddedBy: p.AccountID,
			AddedAt: now,
		})
	}

	updated, err := h.Store.SetFeaturedWorks(r.Context(), tagID, works, cfg.MaxFeaturedWorksPerTag, now)
	event := audit.Event{
		Action:  audit.Define("tags.admin.featured.set"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("video_tag", strconv.FormatInt(tagID, 10)),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, TagFeaturedListData{
			TagID:         updated.TagID,
			FeaturedWorks: toFeaturedWorkItems(updated.FeaturedWorks),
		})
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "tags.not_found")
	case errors.Is(err, api.ErrMerged):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "tags.tag_merged")
	case errors.Is(err, api.ErrFeaturedLimit):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.featured_limit_reached")
	default:
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
	}
}

func (h Handlers) adminRemoveFeatured(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	tagID, ok := parsePositiveTagID(r.PathValue("tagId"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_id")
		return
	}
	kind := strings.ToLower(strings.TrimSpace(r.PathValue("kind")))
	workID := strings.TrimSpace(r.PathValue("workId"))
	if !validWorkKindRe.MatchString(kind) || workID == "" || utf8.RuneCountInString(workID) > maxWorkIDRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_input")
		return
	}
	_, err := h.Store.RemoveFeaturedWork(r.Context(), tagID, kind, workID, h.nowMillis())
	event := audit.Event{
		Action:  audit.Define("tags.admin.featured.remove"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("video_tag", strconv.FormatInt(tagID, 10)),
		Outcome: audit.Succeeded,
	}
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
