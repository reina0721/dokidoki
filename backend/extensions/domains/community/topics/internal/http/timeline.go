package httpapi

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/api"
)

func parseOptionalRFC3339(raw string) (int64, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, true
	}
	if ts, err := time.Parse(time.RFC3339Nano, trimmed); err == nil {
		return ts.UTC().UnixMilli(), true
	}
	if ts, err := time.Parse(time.RFC3339, trimmed); err == nil {
		return ts.UTC().UnixMilli(), true
	}
	return 0, false
}

func validSourceURL(raw string) bool {
	if raw == "" {
		return true
	}
	if utf8.RuneCountInString(raw) > maxSourceURLRunes {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	return (scheme == "http" || scheme == "https") && u.Host != ""
}

func (h Handlers) listTimeline(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	topic, ok := h.requireTopic(w, r)
	if !ok {
		return
	}
	if topic.Status != api.TopicStatusActive && !h.isAdminPrincipal(r.Context(), viewer) {
		h.writeErr(w, r, http.StatusNotFound, "topics.not_found")
		return
	}

	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 50, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_pagination", errs...)
		return
	}
	order := strings.ToLower(strings.TrimSpace(q.Get("order")))
	if order == "" {
		order = api.TimelineOrderDesc
	}
	if order != api.TimelineOrderDesc && order != api.TimelineOrderAsc {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_pagination")
		return
	}
	stageTag := strings.TrimSpace(q.Get("stageTag"))
	if utf8.RuneCountInString(stageTag) > maxStageTagRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_input")
		return
	}

	rows, total, err := h.Store.ListTimelineEvents(r.Context(), api.ListTimelineQuery{
		TopicID:  topic.TopicID,
		Order:    order,
		StageTag: stageTag,
		Page:     pg.Page,
		PageSize: pg.PageSize,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "topics.service_unavailable")
		return
	}

	var viewerID string
	if viewer != nil {
		viewerID = viewer.AccountID
	}
	accountIDs := make([]string, 0, len(rows)*2)
	resolvedWorks := make([]*content.WorkSummary, len(rows))
	for i, ev := range rows {
		if ev.AuthorAccountID != "" {
			accountIDs = append(accountIDs, ev.AuthorAccountID)
		}
		if h.Works != nil && ev.LinkedWorkKind != "" && ev.LinkedWorkID != "" {
			ws, found, wErr := h.Works.ResolveWork(r.Context(), viewerID, ev.LinkedWorkKind, ev.LinkedWorkID)
			if wErr == nil && found {
				copyWS := ws
				resolvedWorks[i] = &copyWS
				if ws.AuthorAccountID != "" {
					accountIDs = append(accountIDs, ws.AuthorAccountID)
				}
			}
		}
	}
	cards := h.fetchProfileMap(r.Context(), accountIDs)

	items := make([]TimelineEventDTO, 0, len(rows))
	for i, ev := range rows {
		aCard, hasAuthor := cards[ev.AuthorAccountID]
		var linkedDTO *WorkSummaryDTO
		if ws := resolvedWorks[i]; ws != nil {
			wCard, hasWAuthor := cards[ws.AuthorAccountID]
			linkedDTO = toWorkSummaryDTO(*ws, toUserCard(wCard, hasWAuthor))
		}
		items = append(items, toTimelineEventDTO(ev, toUserCard(aCard, hasAuthor), linkedDTO))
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

func (h Handlers) createTimelineEvent(w http.ResponseWriter, r *http.Request, p access.Principal) {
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

	var in CreateTimelineEventRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	title := strings.TrimSpace(in.Title)
	if title == "" || utf8.RuneCountInString(title) > maxTitleRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_input")
		return
	}
	summary := strings.TrimSpace(in.Summary)
	if utf8.RuneCountInString(summary) > maxEventSummaryRune {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_input")
		return
	}
	stageTag := strings.TrimSpace(in.StageTag)
	if utf8.RuneCountInString(stageTag) > maxStageTagRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_input")
		return
	}
	occurredAt, tsOK := parseOptionalRFC3339(in.OccurredAt)
	if !tsOK {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_input")
		return
	}
	if occurredAt == 0 {
		occurredAt = h.nowMillis()
	}

	linkedKind := strings.ToLower(strings.TrimSpace(in.LinkedWorkKind))
	linkedID := strings.TrimSpace(in.LinkedWorkID)
	if (linkedKind == "") != (linkedID == "") {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_input")
		return
	}
	if linkedKind != "" && !isValidWorkKind(linkedKind) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_work_kind")
		return
	}
	if len(linkedID) > maxWorkIDLen {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_input")
		return
	}

	sourceURL := strings.TrimSpace(in.SourceURL)
	if !validSourceURL(sourceURL) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_input")
		return
	}

	var act contentfilter.Action
	if title, act = h.filterText(r.Context(), title); act == contentfilter.ActionReject {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.content_blocked")
		return
	}
	if summary, act = h.filterText(r.Context(), summary); act == contentfilter.ActionReject {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.content_blocked")
		return
	}
	if stageTag, act = h.filterText(r.Context(), stageTag); act == contentfilter.ActionReject {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.content_blocked")
		return
	}

	cfg := h.settings(r.Context())
	ev, err := h.Store.CreateTimelineEvent(r.Context(), api.CreateTimelineEventInput{
		TopicID:         topic.TopicID,
		Title:           title,
		Summary:         summary,
		OccurredAt:      occurredAt,
		SortOrder:       in.SortOrder,
		StageTag:        stageTag,
		LinkedWorkKind:  linkedKind,
		LinkedWorkID:    linkedID,
		SourceURL:       sourceURL,
		AuthorAccountID: p.AccountID,
		AuthorUID:       p.UID,
		MaxEvents:       cfg.MaxTimelineEventsPerTopic,
		Now:             h.nowMillis(),
	})
	if isAdmin {
		event := audit.Event{
			Action:  audit.Define("topics.timeline.create"),
			Actor:   audit.UUID(p.AccountID),
			Object:  audit.Ref("topic", topic.TopicID),
			Outcome: audit.Succeeded,
		}
		if err != nil {
			if errors.Is(err, api.ErrTopicNotFound) || errors.Is(err, api.ErrTimelineLimitReached) {
				event.Outcome = audit.Denied
			} else {
				event.Outcome = audit.WriteFailure(err)
			}
		}
		// Audit emission is non-fatal after admin timeline creation completes.
		_ = audit.Emit(r.Context(), h.Audit, event)
	}

	switch {
	case errors.Is(err, api.ErrTopicNotFound):
		h.writeErr(w, r, http.StatusNotFound, "topics.not_found")
	case errors.Is(err, api.ErrTimelineLimitReached):
		h.writeErr(w, r, http.StatusConflict, "topics.timeline_limit_reached")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "topics.service_unavailable")
	default:
		cards := h.fetchProfileMap(r.Context(), []string{p.AccountID})
		card, hasCard := cards[p.AccountID]
		h.Responder.Created(w, r, toTimelineEventDTO(ev, toUserCard(card, hasCard), nil))
	}
}

func (h Handlers) updateTimelineEvent(w http.ResponseWriter, r *http.Request, p access.Principal) {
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
	eventID := strings.TrimSpace(r.PathValue("eventId"))
	if eventID == "" {
		h.writeErr(w, r, http.StatusNotFound, "topics.timeline_event_not_found")
		return
	}

	var in UpdateTimelineEventRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}

	upd := api.UpdateTimelineEventInput{
		TopicID: topic.TopicID,
		EventID: eventID,
		Now:     h.nowMillis(),
	}
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if t == "" || utf8.RuneCountInString(t) > maxTitleRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_input")
			return
		}
		var act contentfilter.Action
		if t, act = h.filterText(r.Context(), t); act == contentfilter.ActionReject {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.content_blocked")
			return
		}
		upd.Title = &t
	}
	if in.Summary != nil {
		s := strings.TrimSpace(*in.Summary)
		if utf8.RuneCountInString(s) > maxEventSummaryRune {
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
	if in.OccurredAt != nil {
		ts, valid := parseOptionalRFC3339(*in.OccurredAt)
		if !valid || ts <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_input")
			return
		}
		upd.OccurredAt = &ts
	}
	if in.SortOrder != nil {
		v := *in.SortOrder
		upd.SortOrder = &v
	}
	if in.StageTag != nil {
		tag := strings.TrimSpace(*in.StageTag)
		if utf8.RuneCountInString(tag) > maxStageTagRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_input")
			return
		}
		var act contentfilter.Action
		if tag, act = h.filterText(r.Context(), tag); act == contentfilter.ActionReject {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.content_blocked")
			return
		}
		upd.StageTag = &tag
	}
	if in.LinkedWorkKind != nil || in.LinkedWorkID != nil {
		var kind, wid string
		if in.LinkedWorkKind != nil {
			kind = strings.ToLower(strings.TrimSpace(*in.LinkedWorkKind))
		}
		if in.LinkedWorkID != nil {
			wid = strings.TrimSpace(*in.LinkedWorkID)
		}
		if (kind == "") != (wid == "") {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_input")
			return
		}
		if kind != "" && !isValidWorkKind(kind) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_work_kind")
			return
		}
		if len(wid) > maxWorkIDLen {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_input")
			return
		}
		upd.LinkedWorkKind = &kind
		upd.LinkedWorkID = &wid
	}
	if in.SourceURL != nil {
		u := strings.TrimSpace(*in.SourceURL)
		if !validSourceURL(u) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_input")
			return
		}
		upd.SourceURL = &u
	}

	saved, err := h.Store.UpdateTimelineEvent(r.Context(), upd)
	if isAdmin {
		event := audit.Event{
			Action:  audit.Define("topics.timeline.update"),
			Actor:   audit.UUID(p.AccountID),
			Object:  audit.Ref("topic_event", eventID),
			Outcome: audit.Succeeded,
		}
		if err != nil {
			if errors.Is(err, api.ErrTimelineEventNotFound) {
				event.Outcome = audit.Denied
			} else {
				event.Outcome = audit.WriteFailure(err)
			}
		}
		// Audit emission is non-fatal after admin timeline update completes.
		_ = audit.Emit(r.Context(), h.Audit, event)
	}

	switch {
	case errors.Is(err, api.ErrTimelineEventNotFound):
		h.writeErr(w, r, http.StatusNotFound, "topics.timeline_event_not_found")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "topics.service_unavailable")
	default:
		cards := h.fetchProfileMap(r.Context(), []string{saved.AuthorAccountID})
		card, hasCard := cards[saved.AuthorAccountID]
		h.Responder.OK(w, r, toTimelineEventDTO(saved, toUserCard(card, hasCard), nil))
	}
}

func (h Handlers) deleteTimelineEvent(w http.ResponseWriter, r *http.Request, p access.Principal) {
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
	eventID := strings.TrimSpace(r.PathValue("eventId"))
	if eventID == "" {
		h.writeErr(w, r, http.StatusNotFound, "topics.timeline_event_not_found")
		return
	}

	err := h.Store.DeleteTimelineEvent(r.Context(), topic.TopicID, eventID, h.nowMillis())
	if isAdmin {
		event := audit.Event{
			Action:  audit.Define("topics.timeline.delete"),
			Actor:   audit.UUID(p.AccountID),
			Object:  audit.Ref("topic_event", eventID),
			Outcome: audit.Succeeded,
		}
		if err != nil {
			if errors.Is(err, api.ErrTimelineEventNotFound) {
				event.Outcome = audit.Denied
			} else {
				event.Outcome = audit.WriteFailure(err)
			}
		}
		// Audit emission is non-fatal after admin timeline deletion completes.
		_ = audit.Emit(r.Context(), h.Audit, event)
	}

	switch {
	case errors.Is(err, api.ErrTimelineEventNotFound):
		h.writeErr(w, r, http.StatusNotFound, "topics.timeline_event_not_found")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "topics.service_unavailable")
	default:
		h.Responder.NoContent(w, r)
	}
}
