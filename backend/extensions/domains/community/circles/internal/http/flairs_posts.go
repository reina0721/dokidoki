package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/internal/template"
)

func (h Handlers) listFlairs(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	circle, ok := h.requireCircle(w, r)
	if !ok {
		return
	}
	if !h.ensureReadableCircle(w, r, circle, viewer) {
		return
	}
	rows, err := h.Store.ListFlairs(r.Context(), circle.CircleID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
		return
	}
	items := make([]FlairDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toFlairDTO(row))
	}
	h.Responder.OK(w, r, items)
}

func (h Handlers) createFlair(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	circle, ok := h.requireCircle(w, r)
	if !ok {
		return
	}
	if _, ok := h.requireCircleMinRole(w, r, circle.CircleID, p.AccountID, api.RoleAdmin); !ok {
		return
	}
	var in CreateFlairRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > maxFlairNameRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	desc := strings.TrimSpace(in.Description)
	if utf8.RuneCountInString(desc) > maxDescriptionRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	color := strings.TrimSpace(in.Color)
	if len(color) > 24 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	var act contentfilter.Action
	if name, act = h.filterText(r.Context(), name); act == contentfilter.ActionReject {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.content_blocked")
		return
	}
	if desc, act = h.filterText(r.Context(), desc); act == contentfilter.ActionReject {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.content_blocked")
		return
	}

	schema, issues := template.ValidateSchema(fromTemplateFieldDTOs(in.TemplateFields), h.Patterns)
	if len(issues) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_template", toTemplateFieldErrors(issues)...)
		return
	}
	cfg := h.settings(r.Context())
	saved, err := h.Store.CreateFlair(r.Context(), api.CreateFlairInput{
		CircleID:           circle.CircleID,
		Name:               name,
		Description:        desc,
		Color:              color,
		SortOrder:          in.SortOrder,
		TemplateFields:     schema,
		MaxFlairsPerCircle: cfg.MaxFlairsPerCircle,
		Now:                h.nowMillis(),
	})
	switch {
	case errors.Is(err, api.ErrFlairLimitReached):
		h.writeErr(w, r, http.StatusForbidden, "circles.flair_limit_reached")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
	default:
		h.Responder.Created(w, r, toFlairDTO(saved))
	}
}

func (h Handlers) updateFlair(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	circle, ok := h.requireCircle(w, r)
	if !ok {
		return
	}
	if _, ok := h.requireCircleMinRole(w, r, circle.CircleID, p.AccountID, api.RoleAdmin); !ok {
		return
	}
	flairID := strings.TrimSpace(r.PathValue("flairId"))
	if flairID == "" {
		h.writeErr(w, r, http.StatusNotFound, "circles.flair_not_found")
		return
	}
	rawBody, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "circles.invalid_input")
		return
	}
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(rawBody, &rawMap); err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "circles.invalid_input")
		return
	}
	var in UpdateFlairRequest
	dec := json.NewDecoder(strings.NewReader(string(rawBody)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "circles.invalid_input")
		return
	}
	_, fieldsSet := rawMap["templateFields"]

	upd := api.UpdateFlairInput{
		CircleID: circle.CircleID,
		FlairID:  flairID,
		Now:      h.nowMillis(),
	}
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" || utf8.RuneCountInString(n) > maxFlairNameRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
			return
		}
		var act contentfilter.Action
		if n, act = h.filterText(r.Context(), n); act == contentfilter.ActionReject {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.content_blocked")
			return
		}
		upd.Name = &n
	}
	if in.Description != nil {
		d := strings.TrimSpace(*in.Description)
		if utf8.RuneCountInString(d) > maxDescriptionRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
			return
		}
		var act contentfilter.Action
		if d, act = h.filterText(r.Context(), d); act == contentfilter.ActionReject {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.content_blocked")
			return
		}
		upd.Description = &d
	}
	if in.Color != nil {
		c := strings.TrimSpace(*in.Color)
		if len(c) > 24 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
			return
		}
		upd.Color = &c
	}
	if in.SortOrder != nil {
		upd.SortOrder = in.SortOrder
	}
	if fieldsSet {
		schema, issues := template.ValidateSchema(fromTemplateFieldDTOs(in.TemplateFields), h.Patterns)
		if len(issues) > 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_template", toTemplateFieldErrors(issues)...)
			return
		}
		upd.TemplateFields = schema
		upd.TemplateFieldsSet = true
	}

	saved, err := h.Store.UpdateFlair(r.Context(), upd)
	switch {
	case errors.Is(err, api.ErrFlairNotFound):
		h.writeErr(w, r, http.StatusNotFound, "circles.flair_not_found")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
	default:
		h.Responder.OK(w, r, toFlairDTO(saved))
	}
}

func (h Handlers) deleteFlair(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	circle, ok := h.requireCircle(w, r)
	if !ok {
		return
	}
	if _, ok := h.requireCircleMinRole(w, r, circle.CircleID, p.AccountID, api.RoleAdmin); !ok {
		return
	}
	flairID := strings.TrimSpace(r.PathValue("flairId"))
	if flairID == "" {
		h.writeErr(w, r, http.StatusNotFound, "circles.flair_not_found")
		return
	}
	err := h.Store.DeleteFlair(r.Context(), circle.CircleID, flairID)
	switch {
	case errors.Is(err, api.ErrFlairNotFound):
		h.writeErr(w, r, http.StatusNotFound, "circles.flair_not_found")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
	default:
		h.Responder.NoContent(w, r)
	}
}

func (h Handlers) ensureCanPost(w http.ResponseWriter, r *http.Request, circle api.Circle, accountID string) bool {
	if circle.Status != api.CircleStatusActive {
		h.writeErr(w, r, http.StatusConflict, "circles.not_active")
		return false
	}
	ban, hasBan, err := h.Store.ActiveBan(r.Context(), circle.CircleID, accountID, h.nowMillis())
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
		return false
	}
	if hasBan {
		if ban.Kind == api.BanKindBan {
			h.writeErr(w, r, http.StatusForbidden, "circles.member_banned")
		} else {
			h.writeErr(w, r, http.StatusForbidden, "circles.member_muted")
		}
		return false
	}
	_, isMem, err := h.Store.GetMember(r.Context(), circle.CircleID, accountID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
		return false
	}
	if !isMem {
		h.writeErr(w, r, http.StatusForbidden, "circles.membership_required")
		return false
	}
	return true
}

func (h Handlers) createPost(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	circle, ok := h.requireCircle(w, r)
	if !ok {
		return
	}
	if !h.ensureCanPost(w, r, circle, p.AccountID) {
		return
	}

	var in CreatePostRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	title := strings.TrimSpace(in.Title)
	if title == "" || utf8.RuneCountInString(title) > maxPostTitleRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	body := strings.TrimSpace(in.Body)
	if body == "" || utf8.RuneCountInString(body) > maxPostBodyRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	mediaKeys, validMedia := normalizeMediaKeys(in.MediaKeys)
	if !validMedia {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	tagIDs, validTags := h.normalizeTagIDs(r.Context(), in.TagIDs)
	if !validTags {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}

	flairID := strings.TrimSpace(in.FlairID)
	var tmplVals map[string]string
	if flairID != "" {
		flair, err := h.Store.GetFlair(r.Context(), circle.CircleID, flairID)
		if errors.Is(err, api.ErrFlairNotFound) {
			h.writeErr(w, r, http.StatusNotFound, "circles.flair_not_found")
			return
		}
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
			return
		}
		validated, issues := template.ValidateValues(flair.TemplateFields, in.TemplateValues)
		if len(issues) > 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.template_validation_failed", toTemplateFieldErrors(issues)...)
			return
		}
		tmplVals = validated
	} else if len(in.TemplateValues) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.template_validation_failed")
		return
	}

	postStatus := api.PostStatusActive
	flagged := false
	title, titleAct := h.filterText(r.Context(), title)
	body, bodyAct := h.filterText(r.Context(), body)
	worst := titleAct
	if bodyAct.Severity() > worst.Severity() {
		worst = bodyAct
	}
	for k, v := range tmplVals {
		sanitized, act := h.filterText(r.Context(), v)
		tmplVals[k] = sanitized
		if act.Severity() > worst.Severity() {
			worst = act
		}
	}
	switch worst {
	case contentfilter.ActionReject:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.content_blocked")
		return
	case contentfilter.ActionSilentQueue:
		postStatus = api.PostStatusPending
	case contentfilter.ActionPostThenReview:
		flagged = true
	}

	cfg := h.settings(r.Context())
	now := h.nowMillis()
	hotScore := template.ComputeHotScore(0, 0, now, cfg.HotGravity)

	saved, err := h.Store.CreatePost(r.Context(), api.CreatePostInput{
		CircleID:        circle.CircleID,
		FlairID:         flairID,
		AuthorAccountID: p.AccountID,
		AuthorUID:       p.UID,
		Title:           title,
		Body:            body,
		TemplateValues:  tmplVals,
		MediaKeys:       mediaKeys,
		TagIDs:          tagIDs,
		Status:          postStatus,
		Flagged:         flagged,
		HotScore:        hotScore,
		IPRegion:        h.resolveIPRegion(r),
		Now:             now,
	})
	switch {
	case errors.Is(err, api.ErrAssetOwnershipMismatch):
		h.writeErr(w, r, http.StatusForbidden, "circles.asset_ownership_mismatch")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
	default:
		cards := h.fetchProfileMap(r.Context(), []string{p.AccountID})
		card, hasCard := cards[p.AccountID]
		h.Responder.Created(w, r, toPostDTO(saved, toAuthorCard(card, hasCard)))
	}
}

func (h Handlers) listPosts(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	circle, ok := h.requireCircle(w, r)
	if !ok {
		return
	}
	if !h.ensureReadableCircle(w, r, circle, viewer) {
		return
	}
	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_pagination", errs...)
		return
	}
	sortMode := strings.ToLower(strings.TrimSpace(q.Get("sort")))
	if sortMode == "" {
		sortMode = api.PostSortLastReplied
	}
	if sortMode != api.PostSortLastReplied && sortMode != api.PostSortLatest && sortMode != api.PostSortHot {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_pagination")
		return
	}
	essenceOnly := false
	if raw := strings.TrimSpace(q.Get("essenceOnly")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
			return
		}
		essenceOnly = parsed
	}
	flairID := strings.TrimSpace(q.Get("flairId"))
	excludedAuthors, excludedTagIDs, textMatch := h.resolveContentBlockPolicy(r.Context(), viewer)

	rows, total, err := h.Store.ListPosts(r.Context(), api.ListPostsQuery{
		CircleID:        circle.CircleID,
		FlairID:         flairID,
		EssenceOnly:     essenceOnly,
		ExcludedAuthors: excludedAuthors,
		ExcludedTagIDs:  excludedTagIDs,
		Sort:            sortMode,
		Page:            pg.Page,
		PageSize:        pg.PageSize,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
		return
	}
	if len(excludedAuthors) > 0 || len(excludedTagIDs) > 0 || textMatch != nil {
		filtered := make([]api.CirclePost, 0, len(rows))
		for _, row := range rows {
			if len(excludedAuthors) > 0 && slices.Contains(excludedAuthors, row.AuthorAccountID) {
				continue
			}
			if len(excludedTagIDs) > 0 && slices.ContainsFunc(row.TagIDs, func(id int64) bool { return slices.Contains(excludedTagIDs, id) }) {
				continue
			}
			if textMatch != nil && (textMatch(row.Title) || textMatch(row.Body)) {
				continue
			}
			filtered = append(filtered, row)
		}
		rows = filtered
	}
	authorIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		authorIDs = append(authorIDs, row.AuthorAccountID)
	}
	cards := h.fetchProfileMap(r.Context(), authorIDs)
	items := make([]PostDTO, 0, len(rows))
	for _, row := range rows {
		card, hasCard := cards[row.AuthorAccountID]
		items = append(items, toPostDTO(row, toAuthorCard(card, hasCard)))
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

func (h Handlers) listEssence(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	circle, ok := h.requireCircle(w, r)
	if !ok {
		return
	}
	if !h.ensureReadableCircle(w, r, circle, viewer) {
		return
	}
	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_pagination", errs...)
		return
	}
	search := strings.TrimSpace(q.Get("q"))
	if utf8.RuneCountInString(search) > maxSearchQueryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	excludedAuthors, excludedTagIDs, textMatch := h.resolveContentBlockPolicy(r.Context(), viewer)
	listing, err := h.Store.ListEssence(r.Context(), api.ListPostsQuery{
		CircleID:        circle.CircleID,
		FlairID:         strings.TrimSpace(q.Get("flairId")),
		EssenceOnly:     true,
		EssenceCategory: strings.TrimSpace(q.Get("category")),
		Query:           search,
		ExcludedAuthors: excludedAuthors,
		ExcludedTagIDs:  excludedTagIDs,
		Sort:            api.PostSortLatest,
		Page:            pg.Page,
		PageSize:        pg.PageSize,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
		return
	}
	if len(excludedAuthors) > 0 || len(excludedTagIDs) > 0 || textMatch != nil {
		filtered := make([]api.CirclePost, 0, len(listing.Posts))
		for _, row := range listing.Posts {
			if len(excludedAuthors) > 0 && slices.Contains(excludedAuthors, row.AuthorAccountID) {
				continue
			}
			if len(excludedTagIDs) > 0 && slices.ContainsFunc(row.TagIDs, func(id int64) bool { return slices.Contains(excludedTagIDs, id) }) {
				continue
			}
			if textMatch != nil && (textMatch(row.Title) || textMatch(row.Body)) {
				continue
			}
			filtered = append(filtered, row)
		}
		listing.Posts = filtered
	}
	flairs, err := h.Store.ListFlairs(r.Context(), circle.CircleID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
		return
	}
	authorIDs := make([]string, 0, len(listing.Posts))
	for _, row := range listing.Posts {
		authorIDs = append(authorIDs, row.AuthorAccountID)
	}
	cards := h.fetchProfileMap(r.Context(), authorIDs)
	posts := make([]PostDTO, 0, len(listing.Posts))
	for _, row := range listing.Posts {
		card, hasCard := cards[row.AuthorAccountID]
		posts = append(posts, toPostDTO(row, toAuthorCard(card, hasCard)))
	}
	flairDTOs := make([]FlairDTO, 0, len(flairs))
	for _, f := range flairs {
		flairDTOs = append(flairDTOs, toFlairDTO(f))
	}
	cats := listing.Categories
	if cats == nil {
		cats = []string{}
	}
	h.Responder.OK(w, r, EssenceLibraryDTO{
		Items:      posts,
		Categories: cats,
		Flairs:     flairDTOs,
	}, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pg.Page,
			PageSize: pg.PageSize,
			Total:    listing.Total,
			HasMore:  int64(pg.Page*pg.PageSize) < listing.Total,
		},
	})
}

func (h Handlers) requirePost(w http.ResponseWriter, r *http.Request) (api.CirclePost, bool) {
	postID := strings.TrimSpace(r.PathValue("postId"))
	if postID == "" {
		h.writeErr(w, r, http.StatusNotFound, "circles.post_not_found")
		return api.CirclePost{}, false
	}
	post, err := h.Store.GetPost(r.Context(), postID)
	if errors.Is(err, api.ErrPostNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "circles.post_not_found")
		return api.CirclePost{}, false
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
		return api.CirclePost{}, false
	}
	return post, true
}

func (h Handlers) getPost(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	post, ok := h.requirePost(w, r)
	if !ok {
		return
	}
	circle, err := h.Store.GetCircle(r.Context(), post.CircleID)
	if errors.Is(err, api.ErrCircleNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "circles.post_not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
		return
	}
	if !h.ensureReadableCircle(w, r, circle, viewer) {
		return
	}
	var viewerID string
	if viewer != nil {
		viewerID = viewer.AccountID
	}
	if post.Status != api.PostStatusActive && viewerID != post.AuthorAccountID {
		h.writeErr(w, r, http.StatusNotFound, "circles.post_not_found")
		return
	}
	cards := h.fetchProfileMap(r.Context(), []string{post.AuthorAccountID})
	card, hasCard := cards[post.AuthorAccountID]
	h.Responder.OK(w, r, toPostDTO(post, toAuthorCard(card, hasCard)))
}

func (h Handlers) updatePost(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	post, ok := h.requirePost(w, r)
	if !ok {
		return
	}
	if post.AuthorAccountID != p.AccountID {
		h.writeErr(w, r, http.StatusForbidden, "circles.forbidden")
		return
	}
	if post.Locked {
		h.writeErr(w, r, http.StatusConflict, "circles.post_locked")
		return
	}
	circle, err := h.Store.GetCircle(r.Context(), post.CircleID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
		return
	}
	if !h.ensureCanPost(w, r, circle, p.AccountID) {
		return
	}

	rawBody, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "circles.invalid_input")
		return
	}
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(rawBody, &rawMap); err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "circles.invalid_input")
		return
	}
	var in UpdatePostRequest
	dec := json.NewDecoder(strings.NewReader(string(rawBody)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "circles.invalid_input")
		return
	}
	_, tmplSet := rawMap["templateValues"]
	_, mediaSet := rawMap["mediaKeys"]
	_, tagIDsSet := rawMap["tagIds"]

	upd := api.UpdatePostInput{
		PostID:         post.PostID,
		ActorAccountID: p.AccountID,
		Now:            h.nowMillis(),
	}
	var worst contentfilter.Action

	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if t == "" || utf8.RuneCountInString(t) > maxPostTitleRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
			return
		}
		var act contentfilter.Action
		t, act = h.filterText(r.Context(), t)
		if act.Severity() > worst.Severity() {
			worst = act
		}
		upd.Title = &t
	}
	if in.Body != nil {
		b := strings.TrimSpace(*in.Body)
		if b == "" || utf8.RuneCountInString(b) > maxPostBodyRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
			return
		}
		var act contentfilter.Action
		b, act = h.filterText(r.Context(), b)
		if act.Severity() > worst.Severity() {
			worst = act
		}
		upd.Body = &b
	}

	effFlairID := post.FlairID
	if in.FlairID != nil {
		f := strings.TrimSpace(*in.FlairID)
		effFlairID = f
		upd.FlairID = &f
	}
	if in.FlairID != nil || tmplSet {
		vals := post.TemplateValues
		if tmplSet {
			vals = in.TemplateValues
		}
		if effFlairID != "" {
			flair, err := h.Store.GetFlair(r.Context(), post.CircleID, effFlairID)
			if errors.Is(err, api.ErrFlairNotFound) {
				h.writeErr(w, r, http.StatusNotFound, "circles.flair_not_found")
				return
			}
			if err != nil {
				h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
				return
			}
			validated, issues := template.ValidateValues(flair.TemplateFields, vals)
			if len(issues) > 0 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.template_validation_failed", toTemplateFieldErrors(issues)...)
				return
			}
			for k, v := range validated {
				sanitized, act := h.filterText(r.Context(), v)
				validated[k] = sanitized
				if act.Severity() > worst.Severity() {
					worst = act
				}
			}
			upd.TemplateValues = validated
			upd.TemplateValuesSet = true
		} else {
			if len(vals) > 0 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.template_validation_failed")
				return
			}
			upd.TemplateValues = map[string]string{}
			upd.TemplateValuesSet = true
		}
	}
	if worst == contentfilter.ActionReject {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.content_blocked")
		return
	}
	if worst == contentfilter.ActionPostThenReview {
		flag := true
		upd.Flagged = &flag
	}
	if mediaSet {
		keys, valid := normalizeMediaKeys(in.MediaKeys)
		if !valid {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
			return
		}
		upd.MediaKeys = keys
		upd.MediaKeysSet = true
	}
	if tagIDsSet {
		tagIDs, valid := h.normalizeTagIDs(r.Context(), in.TagIDs)
		if !valid {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
			return
		}
		upd.TagIDs = tagIDs
		upd.TagIDsSet = true
	}

	saved, err := h.Store.UpdatePost(r.Context(), upd)
	switch {
	case errors.Is(err, api.ErrPostNotFound):
		h.writeErr(w, r, http.StatusNotFound, "circles.post_not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "circles.forbidden")
	case errors.Is(err, api.ErrAssetOwnershipMismatch):
		h.writeErr(w, r, http.StatusForbidden, "circles.asset_ownership_mismatch")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
	default:
		cards := h.fetchProfileMap(r.Context(), []string{saved.AuthorAccountID})
		card, hasCard := cards[saved.AuthorAccountID]
		h.Responder.OK(w, r, toPostDTO(saved, toAuthorCard(card, hasCard)))
	}
}

func (h Handlers) deletePost(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	postID := strings.TrimSpace(r.PathValue("postId"))
	if postID == "" {
		h.writeErr(w, r, http.StatusNotFound, "circles.post_not_found")
		return
	}
	err := h.Store.DeletePostByAuthor(r.Context(), postID, p.AccountID, h.nowMillis())
	switch {
	case errors.Is(err, api.ErrPostNotFound):
		h.writeErr(w, r, http.StatusNotFound, "circles.post_not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "circles.forbidden")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
	default:
		h.Responder.NoContent(w, r)
	}
}

func (h Handlers) bumpPost(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	post, ok := h.requirePost(w, r)
	if !ok {
		return
	}
	circle, err := h.Store.GetCircle(r.Context(), post.CircleID)
	if errors.Is(err, api.ErrCircleNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "circles.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
		return
	}
	if !h.ensureCanPost(w, r, circle, p.AccountID) {
		return
	}
	if post.Locked {
		h.writeErr(w, r, http.StatusConflict, "circles.post_locked")
		return
	}
	var in BumpPostRequest
	if !h.decodeOptionalBody(w, r, &in) {
		return
	}
	delta := int64(1)
	if in.ReplyDelta != nil {
		if *in.ReplyDelta < 0 || *in.ReplyDelta > 10 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
			return
		}
		delta = *in.ReplyDelta
	}
	cfg := h.settings(r.Context())
	updated, err := h.Store.BumpLastReplied(r.Context(), post.PostID, delta, h.nowMillis(), cfg.HotGravity)
	switch {
	case errors.Is(err, api.ErrPostNotFound):
		h.writeErr(w, r, http.StatusNotFound, "circles.post_not_found")
	case errors.Is(err, api.ErrPostLocked):
		h.writeErr(w, r, http.StatusConflict, "circles.post_locked")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
	default:
		cards := h.fetchProfileMap(r.Context(), []string{updated.AuthorAccountID})
		card, hasCard := cards[updated.AuthorAccountID]
		h.Responder.OK(w, r, toPostDTO(updated, toAuthorCard(card, hasCard)))
	}
}

func (h Handlers) pinPost(w http.ResponseWriter, r *http.Request, p access.Principal) {
	h.togglePostPin(w, r, p, true)
}

func (h Handlers) unpinPost(w http.ResponseWriter, r *http.Request, p access.Principal) {
	h.togglePostPin(w, r, p, false)
}

func (h Handlers) togglePostPin(w http.ResponseWriter, r *http.Request, p access.Principal, pinned bool) {
	w.Header().Set("Cache-Control", "no-store")
	post, ok := h.requirePost(w, r)
	if !ok {
		return
	}
	if _, ok := h.requireCircleMinRole(w, r, post.CircleID, p.AccountID, api.RoleModerator); !ok {
		return
	}
	var in PostModActionRequest
	if !h.decodeOptionalBody(w, r, &in) {
		return
	}
	reason := strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(reason) > maxReasonRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	saved, err := h.Store.SetPostPinned(r.Context(), post.PostID, pinned, p.AccountID, p.UID, reason, h.nowMillis())
	switch {
	case errors.Is(err, api.ErrPostNotFound):
		h.writeErr(w, r, http.StatusNotFound, "circles.post_not_found")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
	default:
		cards := h.fetchProfileMap(r.Context(), []string{saved.AuthorAccountID})
		card, hasCard := cards[saved.AuthorAccountID]
		h.Responder.OK(w, r, toPostDTO(saved, toAuthorCard(card, hasCard)))
	}
}

func (h Handlers) essencePost(w http.ResponseWriter, r *http.Request, p access.Principal) {
	h.togglePostEssence(w, r, p, true)
}

func (h Handlers) unessencePost(w http.ResponseWriter, r *http.Request, p access.Principal) {
	h.togglePostEssence(w, r, p, false)
}

func (h Handlers) togglePostEssence(w http.ResponseWriter, r *http.Request, p access.Principal, essence bool) {
	w.Header().Set("Cache-Control", "no-store")
	post, ok := h.requirePost(w, r)
	if !ok {
		return
	}
	if _, ok := h.requireCircleMinRole(w, r, post.CircleID, p.AccountID, api.RoleModerator); !ok {
		return
	}
	var in PostModActionRequest
	if !h.decodeOptionalBody(w, r, &in) {
		return
	}
	reason := strings.TrimSpace(in.Reason)
	category := strings.TrimSpace(in.Category)
	if utf8.RuneCountInString(reason) > maxReasonRunes || utf8.RuneCountInString(category) > maxCategoryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	saved, err := h.Store.SetPostEssence(r.Context(), post.PostID, essence, category, p.AccountID, p.UID, reason, h.nowMillis())
	switch {
	case errors.Is(err, api.ErrPostNotFound):
		h.writeErr(w, r, http.StatusNotFound, "circles.post_not_found")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
	default:
		cards := h.fetchProfileMap(r.Context(), []string{saved.AuthorAccountID})
		card, hasCard := cards[saved.AuthorAccountID]
		h.Responder.OK(w, r, toPostDTO(saved, toAuthorCard(card, hasCard)))
	}
}

func (h Handlers) lockPost(w http.ResponseWriter, r *http.Request, p access.Principal) {
	h.togglePostLock(w, r, p, true)
}

func (h Handlers) unlockPost(w http.ResponseWriter, r *http.Request, p access.Principal) {
	h.togglePostLock(w, r, p, false)
}

func (h Handlers) togglePostLock(w http.ResponseWriter, r *http.Request, p access.Principal, locked bool) {
	w.Header().Set("Cache-Control", "no-store")
	post, ok := h.requirePost(w, r)
	if !ok {
		return
	}
	if _, ok := h.requireCircleMinRole(w, r, post.CircleID, p.AccountID, api.RoleModerator); !ok {
		return
	}
	var in PostModActionRequest
	if !h.decodeOptionalBody(w, r, &in) {
		return
	}
	reason := strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(reason) > maxReasonRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	saved, err := h.Store.SetPostLocked(r.Context(), post.PostID, locked, p.AccountID, p.UID, reason, h.nowMillis())
	switch {
	case errors.Is(err, api.ErrPostNotFound):
		h.writeErr(w, r, http.StatusNotFound, "circles.post_not_found")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
	default:
		cards := h.fetchProfileMap(r.Context(), []string{saved.AuthorAccountID})
		card, hasCard := cards[saved.AuthorAccountID]
		h.Responder.OK(w, r, toPostDTO(saved, toAuthorCard(card, hasCard)))
	}
}

func (h Handlers) removePost(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	post, ok := h.requirePost(w, r)
	if !ok {
		return
	}
	if _, ok := h.requireCircleMinRole(w, r, post.CircleID, p.AccountID, api.RoleModerator); !ok {
		return
	}
	var in PostModActionRequest
	if !h.decodeOptionalBody(w, r, &in) {
		return
	}
	reason := strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(reason) > maxReasonRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "circles.invalid_input")
		return
	}
	err := h.Store.RemovePostByModerator(r.Context(), post.PostID, p.AccountID, p.UID, reason, h.nowMillis())
	switch {
	case errors.Is(err, api.ErrPostNotFound):
		h.writeErr(w, r, http.StatusNotFound, "circles.post_not_found")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "circles.service_unavailable")
	default:
		h.Responder.NoContent(w, r)
	}
}

func normalizeMediaKeys(in []string) ([]string, bool) {
	if len(in) > maxPostMediaKeys {
		return nil, false
	}
	out := make([]string, 0, len(in))
	for _, raw := range in {
		k := strings.TrimSpace(raw)
		if k == "" {
			continue
		}
		if len(k) > 512 {
			return nil, false
		}
		if !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out, true
}

func toTemplateFieldErrors(issues []template.ValidationIssue) []transport.FieldError {
	out := make([]transport.FieldError, len(issues))
	for i, iss := range issues {
		out[i] = transport.FieldError{
			Field:   iss.Field,
			Code:    iss.Code,
			Message: iss.Code,
		}
	}
	return out
}
