package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/api"
)

func (h Handlers) createSeries(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	cfg := h.loadConfig(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.feature_disabled")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(principal.AccountID))
	defer release()
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}

	var req CreateSeriesRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" || utf8.RuneCountInString(title) > maxTitleRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "title", Code: "validation.invalid_length", Message: "title is required and bounded",
		})
		return
	}
	summary := strings.TrimSpace(req.Summary)
	if utf8.RuneCountInString(summary) > maxSummaryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "summary", Code: "validation.invalid_length", Message: "summary exceeds maximum length",
		})
		return
	}
	coverKey := strings.TrimSpace(req.CoverKey)
	if coverKey != "" && !objectstore.ValidObjectKey(coverKey) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "coverKey", Code: "validation.invalid_format", Message: "invalid coverKey",
		})
		return
	}
	dir := strings.ToLower(strings.TrimSpace(req.ReadingDirection))
	if dir == "" {
		dir = api.ReadingDirectionRTL
	}
	if !api.ValidReadingDirection(dir) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "readingDirection", Code: "validation.invalid_enum", Message: "readingDirection must be webtoon, rtl, or ltr",
		})
		return
	}
	status := strings.ToLower(strings.TrimSpace(req.Status))
	if status == "" {
		status = api.SeriesStatusOngoing
	}
	if !api.ValidSeriesStatus(status) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "status", Code: "validation.invalid_enum", Message: "status must be ongoing, completed, or hiatus",
		})
		return
	}
	sensitivity := strings.ToLower(strings.TrimSpace(req.SensitivityRating))
	if sensitivity == "" {
		sensitivity = api.SensitivityAllAges
	}
	if !api.ValidSensitivityRating(sensitivity) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "sensitivityRating", Code: "validation.invalid_enum", Message: "invalid sensitivityRating",
		})
		return
	}
	aigc := strings.ToLower(strings.TrimSpace(req.AIGCDeclaration))
	if aigc == "" {
		aigc = api.AIGCNone
	}
	if !api.ValidAIGCDeclaration(aigc) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "aigcDeclaration", Code: "validation.invalid_enum", Message: "invalid aigcDeclaration",
		})
		return
	}
	tagIDs, ok := sanitizeTagIDs(req.TagIDs)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "tagIds", Code: "validation.invalid_format", Message: "invalid tagIds",
		})
		return
	}
	if h.Tags != nil && len(tagIDs) > 0 {
		if canon, err := h.Tags.CanonicalizeIDs(r.Context(), tagIDs); err == nil {
			tagIDs = canon
		}
	}

	titleDec := contentfilter.Check(r.Context(), h.ContentFilter, title)
	sumDec := contentfilter.Check(r.Context(), h.ContentFilter, summary)
	if titleDec.Action == contentfilter.ActionReject || sumDec.Action == contentfilter.ActionReject {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.content_rejected")
		return
	}
	if titleDec.Action == contentfilter.ActionMask {
		title = titleDec.Sanitized
	}
	if sumDec.Action == contentfilter.ActionMask {
		summary = sumDec.Sanitized
	}

	created, err := h.Store.CreateSeries(r.Context(), api.CreateSeriesInput{
		AuthorAccountID:   principal.AccountID,
		AuthorUID:         principal.UID,
		Title:             title,
		Summary:           summary,
		CoverKey:          coverKey,
		ReadingDirection:  dir,
		Status:            status,
		SensitivityRating: sensitivity,
		AIGCDeclaration:   aigc,
		TagIDs:            tagIDs,
		Now:               h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	authors, tags := h.hydrateAuthorsAndTags(r.Context(), r, []string{created.AuthorAccountID}, created.TagIDs)
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.Created(w, r, toSeriesDTO(created, authors, tags))
}

func (h Handlers) listSeries(w http.ResponseWriter, r *http.Request, principal *access.Principal) {
	cfg := h.loadConfig(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.feature_disabled")
		return
	}
	var subj admission.Subject
	viewerID := ""
	if principal != nil {
		viewerID = principal.AccountID
		subj = admission.VerifiedUUID(viewerID)
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Lookup, subj)
	defer release()
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}

	comp, err := h.Guard.EvaluateCompliance(r.Context(), principal, access.RatingAll, true)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.service_unavailable")
		return
	}

	q := r.URL.Query()
	pageCfg, pageErrs := transport.ParseOffsetPage(q, 20, 100, nil, "", "desc")
	if len(pageErrs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", pageErrs...)
		return
	}

	var authorUID *int64
	if rawUID := strings.TrimSpace(q.Get("authorUid")); rawUID != "" {
		uid, err := strconv.ParseInt(rawUID, 10, 64)
		if err != nil || uid <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "authorUid", Code: "validation.invalid_integer", Message: "authorUid must be a positive integer",
			})
			return
		}
		authorUID = &uid
	}
	status := strings.ToLower(strings.TrimSpace(q.Get("status")))
	if status != "" && !api.ValidSeriesStatus(status) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "status", Code: "validation.invalid_enum", Message: "invalid series status filter",
		})
		return
	}
	sensitivity := strings.ToLower(strings.TrimSpace(q.Get("sensitivity")))
	if sensitivity != "" && !api.ValidSensitivityRating(sensitivity) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "sensitivity", Code: "validation.invalid_enum", Message: "invalid sensitivity filter",
		})
		return
	}
	excludeAIGC, _, ok := parseOptionalBool(q.Get("excludeAigc"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "excludeAigc", Code: "validation.invalid_boolean", Message: "excludeAigc must be boolean",
		})
		return
	}
	aigcOnly, _, ok := parseOptionalBool(q.Get("aigcOnly"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "aigcOnly", Code: "validation.invalid_boolean", Message: "aigcOnly must be boolean",
		})
		return
	}
	if excludeAIGC && aigcOnly {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "aigcOnly", Code: "validation.conflicting_parameters", Message: "excludeAigc and aigcOnly cannot both be true",
		})
		return
	}
	tagIDs, ok := parseCSVInt64(q.Get("tagIds"), maxTagIDs)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
			Field: "tagIds", Code: "validation.invalid_format", Message: "invalid tagIds",
		})
		return
	}
	if h.Tags != nil && len(tagIDs) > 0 {
		if expanded, err := h.Tags.ExpandQueryIDs(r.Context(), tagIDs, true); err == nil && len(expanded) > 0 {
			tagIDs = expanded
		}
	}

	blockedAuthors, blockedTagIDs, textBlocked := h.resolveBlockedLists(r.Context(), viewerID)

	items, total, err := h.Store.ListSeries(r.Context(), api.ListSeriesQuery{
		AuthorUID:       authorUID,
		Status:          status,
		Sensitivity:     sensitivity,
		ExcludeAIGC:     excludeAIGC,
		AIGCOnly:        aigcOnly,
		TagIDs:          tagIDs,
		YouthOnly:       comp.YouthOnly,
		ExcludedAuthors: blockedAuthors,
		ExcludedTagIDs:  blockedTagIDs,
		Page:            pageCfg.Page,
		PageSize:        pageCfg.PageSize,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.service_unavailable")
		return
	}

	var authorIDs []string
	var allTagIDs []int64
	filtered := make([]api.MangaSeries, 0, len(items))
	for _, s := range items {
		if textBlocked != nil && (textBlocked(s.Title) || textBlocked(s.Summary)) {
			continue
		}
		filtered = append(filtered, s)
		authorIDs = append(authorIDs, s.AuthorAccountID)
		allTagIDs = append(allTagIDs, s.TagIDs...)
	}
	authors, tags := h.hydrateAuthorsAndTags(r.Context(), r, authorIDs, allTagIDs)
	dtos := make([]MangaSeriesDTO, 0, len(filtered))
	for _, s := range filtered {
		dtos = append(dtos, toSeriesDTO(s, authors, tags))
	}

	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, dtos, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pageCfg.Page,
			PageSize: pageCfg.PageSize,
			Total:    total,
			HasMore:  int64(pageCfg.Page)*int64(pageCfg.PageSize) < total,
		},
	})
}

func (h Handlers) getSeries(w http.ResponseWriter, r *http.Request, principal *access.Principal) {
	cfg := h.loadConfig(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.feature_disabled")
		return
	}
	var subj admission.Subject
	viewerID := ""
	if principal != nil {
		viewerID = principal.AccountID
		subj = admission.VerifiedUUID(viewerID)
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Lookup, subj)
	defer release()
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}

	seriesID := strings.TrimSpace(r.PathValue("seriesId"))
	if seriesID == "" {
		h.writeErr(w, r, http.StatusNotFound, "visualworks.series_not_found")
		return
	}
	series, err := h.Store.GetSeries(r.Context(), seriesID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}

	isOwner := viewerID != "" && viewerID == series.AuthorAccountID
	if !isOwner {
		blocked, err := h.checker().IsBlockedBetween(r.Context(), viewerID, series.AuthorAccountID, series.AuthorUID)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.service_unavailable")
			return
		}
		if blocked {
			h.writeErr(w, r, http.StatusForbidden, "visualworks.blocked")
			return
		}
		comp, err := h.Guard.EvaluateCompliance(r.Context(), principal, access.RatingAll, true)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.service_unavailable")
			return
		}
		if comp.YouthOnly && series.SensitivityRating == api.SensitivitySensitiveMask {
			h.writeErr(w, r, http.StatusForbidden, "visualworks.youth_mode_restricted")
			return
		}
	}

	h.applyAuthorIndexingHeaders(r.Context(), w, series.AuthorAccountID, false)
	authors, tags := h.hydrateAuthorsAndTags(r.Context(), r, []string{series.AuthorAccountID}, series.TagIDs)
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, toSeriesDTO(series, authors, tags))
}

func (h Handlers) updateSeries(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	cfg := h.loadConfig(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.feature_disabled")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(principal.AccountID))
	defer release()
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}

	seriesID := strings.TrimSpace(r.PathValue("seriesId"))
	if seriesID == "" {
		h.writeErr(w, r, http.StatusNotFound, "visualworks.series_not_found")
		return
	}
	var req UpdateSeriesRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}

	in := api.UpdateSeriesInput{
		SeriesID:       seriesID,
		ActorAccountID: principal.AccountID,
		Now:            h.nowMillis(),
	}
	if req.Title != nil {
		t := strings.TrimSpace(*req.Title)
		if t == "" || utf8.RuneCountInString(t) > maxTitleRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "title", Code: "validation.invalid_length", Message: "invalid title",
			})
			return
		}
		dec := contentfilter.Check(r.Context(), h.ContentFilter, t)
		if dec.Action == contentfilter.ActionReject {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.content_rejected")
			return
		}
		if dec.Action == contentfilter.ActionMask {
			t = dec.Sanitized
		}
		in.Title = &t
	}
	if req.Summary != nil {
		s := strings.TrimSpace(*req.Summary)
		if utf8.RuneCountInString(s) > maxSummaryRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "summary", Code: "validation.invalid_length", Message: "invalid summary",
			})
			return
		}
		dec := contentfilter.Check(r.Context(), h.ContentFilter, s)
		if dec.Action == contentfilter.ActionReject {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.content_rejected")
			return
		}
		if dec.Action == contentfilter.ActionMask {
			s = dec.Sanitized
		}
		in.Summary = &s
	}
	if req.CoverKey != nil {
		ck := strings.TrimSpace(*req.CoverKey)
		if ck != "" && !objectstore.ValidObjectKey(ck) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "coverKey", Code: "validation.invalid_format", Message: "invalid coverKey",
			})
			return
		}
		in.CoverKey = &ck
	}
	if req.ReadingDirection != nil {
		rd := strings.ToLower(strings.TrimSpace(*req.ReadingDirection))
		if !api.ValidReadingDirection(rd) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "readingDirection", Code: "validation.invalid_enum", Message: "invalid readingDirection",
			})
			return
		}
		in.ReadingDirection = &rd
	}
	if req.Status != nil {
		st := strings.ToLower(strings.TrimSpace(*req.Status))
		if !api.ValidSeriesStatus(st) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "status", Code: "validation.invalid_enum", Message: "invalid status",
			})
			return
		}
		in.Status = &st
	}
	if req.SensitivityRating != nil {
		sr := strings.ToLower(strings.TrimSpace(*req.SensitivityRating))
		if !api.ValidSensitivityRating(sr) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "sensitivityRating", Code: "validation.invalid_enum", Message: "invalid sensitivityRating",
			})
			return
		}
		in.SensitivityRating = &sr
	}
	if req.AIGCDeclaration != nil {
		ad := strings.ToLower(strings.TrimSpace(*req.AIGCDeclaration))
		if !api.ValidAIGCDeclaration(ad) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "aigcDeclaration", Code: "validation.invalid_enum", Message: "invalid aigcDeclaration",
			})
			return
		}
		in.AIGCDeclaration = &ad
	}
	if req.TagIDs != nil {
		tids, ok := sanitizeTagIDs(*req.TagIDs)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "visualworks.invalid_request", transport.FieldError{
				Field: "tagIds", Code: "validation.invalid_format", Message: "invalid tagIds",
			})
			return
		}
		if h.Tags != nil && len(tids) > 0 {
			if canon, err := h.Tags.CanonicalizeIDs(r.Context(), tids); err == nil {
				tids = canon
			}
		}
		in.TagIDs = &tids
	}

	updated, err := h.Store.UpdateSeries(r.Context(), in)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	authors, tags := h.hydrateAuthorsAndTags(r.Context(), r, []string{updated.AuthorAccountID}, updated.TagIDs)
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, toSeriesDTO(updated, authors, tags))
}

func (h Handlers) deleteSeries(w http.ResponseWriter, r *http.Request, principal access.Principal) {
	cfg := h.loadConfig(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.feature_disabled")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(principal.AccountID))
	defer release()
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	seriesID := strings.TrimSpace(r.PathValue("seriesId"))
	if seriesID == "" {
		h.writeErr(w, r, http.StatusNotFound, "visualworks.series_not_found")
		return
	}
	if err := h.Store.DeleteSeries(r.Context(), seriesID, principal.AccountID, h.nowMillis()); err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) getSeriesDirectory(w http.ResponseWriter, r *http.Request, principal *access.Principal) {
	cfg := h.loadConfig(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.feature_disabled")
		return
	}
	var subj admission.Subject
	viewerID := ""
	if principal != nil {
		viewerID = principal.AccountID
		subj = admission.VerifiedUUID(viewerID)
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Lookup, subj)
	defer release()
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}

	seriesID := strings.TrimSpace(r.PathValue("seriesId"))
	if seriesID == "" {
		h.writeErr(w, r, http.StatusNotFound, "visualworks.series_not_found")
		return
	}
	series, err := h.Store.GetSeries(r.Context(), seriesID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}

	isOwner := viewerID != "" && viewerID == series.AuthorAccountID
	youthOnly := false
	if !isOwner {
		blocked, err := h.checker().IsBlockedBetween(r.Context(), viewerID, series.AuthorAccountID, series.AuthorUID)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.service_unavailable")
			return
		}
		if blocked {
			h.writeErr(w, r, http.StatusForbidden, "visualworks.blocked")
			return
		}
		comp, err := h.Guard.EvaluateCompliance(r.Context(), principal, access.RatingAll, true)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.service_unavailable")
			return
		}
		youthOnly = comp.YouthOnly
		if youthOnly && series.SensitivityRating == api.SensitivitySensitiveMask {
			h.writeErr(w, r, http.StatusForbidden, "visualworks.youth_mode_restricted")
			return
		}
	}

	chapters, err := h.Store.ListSeriesChapters(r.Context(), seriesID, false, youthOnly)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.service_unavailable")
		return
	}
	chDTOs := make([]ChapterRefDTO, 0, len(chapters))
	for _, ch := range chapters {
		chDTOs = append(chDTOs, toChapterRefDTO(ch))
	}

	h.applyAuthorIndexingHeaders(r.Context(), w, series.AuthorAccountID, false)
	authors, tags := h.hydrateAuthorsAndTags(r.Context(), r, []string{series.AuthorAccountID}, series.TagIDs)
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, SeriesDirectoryDTO{
		Series:        toSeriesDTO(series, authors, tags),
		Chapters:      chDTOs,
		TotalChapters: int64(len(chDTOs)),
	})
}

func (h Handlers) getNavigation(w http.ResponseWriter, r *http.Request, principal *access.Principal) {
	cfg := h.loadConfig(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.feature_disabled")
		return
	}
	var subj admission.Subject
	viewerID := ""
	if principal != nil {
		viewerID = principal.AccountID
		subj = admission.VerifiedUUID(viewerID)
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Lookup, subj)
	defer release()
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}

	workID := strings.TrimSpace(r.PathValue("workId"))
	if workID == "" {
		h.writeErr(w, r, http.StatusNotFound, "visualworks.not_found")
		return
	}
	work, err := h.Store.GetWork(r.Context(), workID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	canView, reason, err := h.checker().CanView(r.Context(), viewerID, work, true)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.service_unavailable")
		return
	}
	if !canView {
		switch reason {
		case "archived", "unavailable":
			h.writeErr(w, r, http.StatusNotFound, "visualworks.not_found")
		case "blocked":
			h.writeErr(w, r, http.StatusForbidden, "visualworks.blocked")
		default:
			h.writeErr(w, r, http.StatusForbidden, "visualworks.access_denied")
		}
		return
	}

	isAuthor := viewerID != "" && viewerID == work.AuthorAccountID
	youthOnly := false
	if !isAuthor {
		comp, err := h.Guard.EvaluateCompliance(r.Context(), principal, access.RatingAll, true)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.service_unavailable")
			return
		}
		youthOnly = comp.YouthOnly
		if youthOnly && work.SensitivityRating == api.SensitivitySensitiveMask {
			h.writeErr(w, r, http.StatusForbidden, "visualworks.youth_mode_restricted")
			return
		}
	}

	nav, err := h.Store.GetChapterNavigation(r.Context(), workID, youthOnly)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}

	resp := NavigationDTO{
		CurrentChapter: toChapterRefDTO(nav.CurrentChapter),
		TotalChapters:  nav.TotalChapters,
	}
	if nav.Series != nil {
		authors, tags := h.hydrateAuthorsAndTags(r.Context(), r, []string{nav.Series.AuthorAccountID}, nav.Series.TagIDs)
		sDTO := toSeriesDTO(*nav.Series, authors, tags)
		resp.Series = &sDTO
	}
	if nav.PreviousChapter != nil {
		p := toChapterRefDTO(*nav.PreviousChapter)
		resp.PreviousChapter = &p
	}
	if nav.NextChapter != nil {
		n := toChapterRefDTO(*nav.NextChapter)
		resp.NextChapter = &n
	}

	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, resp)
}
