package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/ranking"
)

type cachedPartitionsPayload struct {
	Tree []PartitionDTO
	ETag string
}

func (h Handlers) listPartitions(w http.ResponseWriter, r *http.Request) {
	if parseBoolQuery(r.URL.Query().Get("includeHidden")) {
		h.Guard.RequirePermission(permPartitionsWrite, func(w http.ResponseWriter, r *http.Request, _ access.Principal) {
			h.servePartitionsTree(w, r, true)
		})(w, r)
		return
	}
	h.Guard.Optional(func(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
		h.servePartitionsTree(w, r, false)
	})(w, r)
}

func (h Handlers) servePartitionsTree(w http.ResponseWriter, r *http.Request, includeHidden bool) {
	cacheKey := "visible"
	if includeHidden {
		cacheKey = "all"
	}
	payload, err := hotcache.GetOrLoad(r.Context(), h.partitionsCache, cacheKey, func(ctx context.Context) (cachedPartitionsPayload, error) {
		rows, err := h.Store.ListPartitions(ctx, includeHidden)
		if err != nil {
			return cachedPartitionsPayload{}, err
		}
		tree := toPartitionTreeDTO(ranking.BuildPartitionTree(rows))
		raw, _ := json.Marshal(tree)
		sum := sha256.Sum256(raw)
		etag := `W/"` + hex.EncodeToString(sum[:8]) + `"`
		return cachedPartitionsPayload{Tree: tree, ETag: etag}, nil
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
		return
	}

	if includeHidden {
		w.Header().Set("Cache-Control", "private, no-store")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=60")
	}
	w.Header().Set("ETag", payload.ETag)
	if inm := strings.TrimSpace(r.Header.Get("If-None-Match")); inm != "" && inm == payload.ETag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	h.Responder.OK(w, r, payload.Tree)
}

func (h Handlers) getPartition(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	slug := strings.ToLower(strings.TrimSpace(r.PathValue("slug")))
	if slug == "" {
		h.writeErr(w, r, http.StatusNotFound, "discovery.partition_not_found")
		return
	}
	p, err := h.Store.GetPartition(r.Context(), slug)
	if errors.Is(err, api.ErrPartitionNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "discovery.partition_not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
		return
	}
	if !p.Visible && !h.isAdminPrincipal(r.Context(), viewer) {
		h.writeErr(w, r, http.StatusForbidden, "discovery.forbidden")
		return
	}
	var children []api.Partition
	if p.Level == 1 {
		rows, listErr := h.Store.ListPartitions(r.Context(), !p.Visible)
		if listErr == nil {
			for _, row := range rows {
				if row.ParentSlug == p.Slug {
					children = append(children, row)
				}
			}
		}
		if children == nil {
			children = []api.Partition{}
		}
	}
	h.Responder.OK(w, r, toPartitionDTO(p, children))
}

func (h Handlers) adminCreatePartition(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in CreatePartitionRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	slug := strings.ToLower(strings.TrimSpace(in.Slug))
	parentSlug := strings.ToLower(strings.TrimSpace(in.ParentSlug))
	if !rePartitionSlug.MatchString(slug) || len(slug) > maxSlugLen {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
		return
	}
	level := in.Level
	if level == 0 {
		if parentSlug == "" {
			level = 1
		} else {
			level = 2
		}
	}
	if (level != 1 && level != 2) || (level == 1 && parentSlug != "") || (level == 2 && parentSlug == "") {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
		return
	}
	titles, ok := validateTitles(in.Titles)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
		return
	}
	desc := strings.TrimSpace(in.Description)
	if utf8.RuneCountInString(desc) > maxDescRunes || !isValidAgeRating(in.AgeRating) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
		return
	}
	visible := true
	if in.Visible != nil {
		visible = *in.Visible
	}
	ageRating := strings.ToLower(strings.TrimSpace(in.AgeRating))
	if ageRating == "" {
		ageRating = access.RatingAll
	}
	created, err := h.Store.CreatePartition(r.Context(), api.Partition{
		Slug:        slug,
		ParentSlug:  parentSlug,
		Level:       level,
		Titles:      titles,
		Description: desc,
		Icon:        strings.TrimSpace(in.Icon),
		SortOrder:   in.SortOrder,
		Visible:     visible,
		AgeRating:   ageRating,
		CreatedAt:   h.nowMillis(),
	})
	event := audit.Event{
		Action:  audit.Define("discovery.partition.create"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("partition", slug),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		h.purgePartitionsCache()
		// Audit emission is non-fatal after partition creation succeeds.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.Responder.Created(w, r, toPartitionDTO(created, nil))
	case errors.Is(err, api.ErrPartitionSlugTaken):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal for duplicate slug creation attempts.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "discovery.partition_slug_taken")
	case errors.Is(err, api.ErrParentPartitionBad):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal for invalid parent partition references.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.parent_partition_invalid")
	default:
		event.Outcome = audit.WriteFailure(err)
		// Audit emission is non-fatal when partition storage fails.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
	}
}

func (h Handlers) adminUpdatePartition(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	slug := strings.ToLower(strings.TrimSpace(r.PathValue("slug")))
	if slug == "" {
		h.writeErr(w, r, http.StatusNotFound, "discovery.partition_not_found")
		return
	}
	var in UpdatePartitionRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	patch := api.PartitionPatch{UpdatedAt: h.nowMillis()}
	if in.ParentSlug != nil {
		norm := strings.ToLower(strings.TrimSpace(*in.ParentSlug))
		patch.ParentSlug = &norm
	}
	if in.Titles != nil {
		titles, ok := validateTitles(in.Titles)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
			return
		}
		patch.Titles = titles
	}
	if in.Description != nil {
		desc := strings.TrimSpace(*in.Description)
		if utf8.RuneCountInString(desc) > maxDescRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
			return
		}
		patch.Description = &desc
	}
	if in.Icon != nil {
		icon := strings.TrimSpace(*in.Icon)
		patch.Icon = &icon
	}
	if in.SortOrder != nil {
		patch.SortOrder = in.SortOrder
	}
	if in.Visible != nil {
		patch.Visible = in.Visible
	}
	if in.AgeRating != nil {
		if !isValidAgeRating(*in.AgeRating) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
			return
		}
		ar := strings.ToLower(strings.TrimSpace(*in.AgeRating))
		if ar == "" {
			ar = access.RatingAll
		}
		patch.AgeRating = &ar
	}

	updated, err := h.Store.UpdatePartition(r.Context(), slug, patch)
	event := audit.Event{
		Action:  audit.Define("discovery.partition.update"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("partition", slug),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		h.purgePartitionsCache()
		// Audit emission is non-fatal after partition update succeeds.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, toPartitionDTO(updated, nil))
	case errors.Is(err, api.ErrPartitionNotFound):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal for missing partition update attempts.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "discovery.partition_not_found")
	case errors.Is(err, api.ErrParentPartitionBad):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal for invalid parent partition updates.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.parent_partition_invalid")
	default:
		event.Outcome = audit.WriteFailure(err)
		// Audit emission is non-fatal on partition update storage failure.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
	}
}

func (h Handlers) adminDeletePartition(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	slug := strings.ToLower(strings.TrimSpace(r.PathValue("slug")))
	if slug == "" {
		h.writeErr(w, r, http.StatusNotFound, "discovery.partition_not_found")
		return
	}
	err := h.Store.DeletePartition(r.Context(), slug)
	event := audit.Event{
		Action:  audit.Define("discovery.partition.delete"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("partition", slug),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		h.purgePartitionsCache()
		// Audit emission is non-fatal after partition deletion succeeds.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrPartitionNotFound):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal for missing partition delete attempts.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "discovery.partition_not_found")
	case errors.Is(err, api.ErrPartitionHasChildren):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal for blocked delete attempts on non-empty parent partitions.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "discovery.partition_has_children")
	default:
		event.Outcome = audit.WriteFailure(err)
		// Audit emission is non-fatal on partition delete storage failure.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
	}
}

func validateTitles(in map[string]string) (map[string]string, bool) {
	if len(in) == 0 {
		return nil, false
	}
	out := make(map[string]string, len(in))
	for loc, title := range in {
		k := strings.TrimSpace(loc)
		v := strings.TrimSpace(title)
		if k == "" || v == "" || utf8.RuneCountInString(v) > maxTitleRunes {
			return nil, false
		}
		out[k] = v
	}
	return out, len(out) > 0
}
