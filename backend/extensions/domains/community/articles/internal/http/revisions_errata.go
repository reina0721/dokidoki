package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/diff"
)

const (
	maxErrataExcerptRunes = 1000
	maxErrataReasonRunes  = 1000
	maxReviewNoteRunes    = 500
)

func (h Handlers) listRevisions(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	articleID := strings.TrimSpace(r.PathValue("articleId"))
	if articleID == "" {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}
	art, err := h.Store.GetArticle(r.Context(), articleID)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	if !h.checkArticleReadable(w, r, viewer, art) {
		return
	}

	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_pagination", errs...)
		return
	}
	revs, total, err := h.Store.ListRevisions(r.Context(), articleID, pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	items := make([]RevisionSummaryDTO, 0, len(revs))
	for _, rev := range revs {
		items = append(items, toRevisionSummary(rev))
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

func (h Handlers) getRevision(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	articleID := strings.TrimSpace(r.PathValue("articleId"))
	revNum, err := strconv.Atoi(strings.TrimSpace(r.PathValue("revision")))
	if err != nil || revNum <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_revision")
		return
	}

	art, err := h.Store.GetArticle(r.Context(), articleID)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	if !h.checkArticleReadable(w, r, viewer, art) {
		return
	}

	rev, err := h.Store.GetRevision(r.Context(), articleID, revNum)
	if errors.Is(err, api.ErrRevisionNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "articles.revision_not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	h.Responder.OK(w, r, toRevisionDetail(rev))
}

func (h Handlers) diffRevisions(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	articleID := strings.TrimSpace(r.PathValue("articleId"))
	fromRevNum, err1 := strconv.Atoi(strings.TrimSpace(r.PathValue("fromRev")))
	toRevNum, err2 := strconv.Atoi(strings.TrimSpace(r.PathValue("toRev")))
	if err1 != nil || err2 != nil || fromRevNum <= 0 || toRevNum <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_revision")
		return
	}

	art, err := h.Store.GetArticle(r.Context(), articleID)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	if !h.checkArticleReadable(w, r, viewer, art) {
		return
	}

	fromRev, err := h.Store.GetRevision(r.Context(), articleID, fromRevNum)
	if errors.Is(err, api.ErrRevisionNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "articles.revision_not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}

	toRev, err := h.Store.GetRevision(r.Context(), articleID, toRevNum)
	if errors.Is(err, api.ErrRevisionNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "articles.revision_not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}

	res := diff.Compare(fromRev.Title, fromRev.Summary, fromRev.Markdown, toRev.Title, toRev.Summary, toRev.Markdown)
	h.Responder.OK(w, r, RevisionDiffDTO{
		ArticleID:      articleID,
		FromRevision:   fromRevNum,
		ToRevision:     toRevNum,
		TitleChanged:   res.TitleChanged,
		SummaryChanged: res.SummaryChanged,
		Segments:       toDiffSegmentDTOs(res.Segments),
		Summary:        toDiffSummaryDTO(res.Summary),
	})
}

func (h Handlers) createErrata(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	articleID := strings.TrimSpace(r.PathValue("articleId"))
	art, err := h.Store.GetArticle(r.Context(), articleID)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	if !h.checkArticleReadable(w, r, &p, art) {
		return
	}

	var in CreateErrataRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}

	paraHash := strings.TrimSpace(in.ParagraphHash)
	orig := strings.TrimSpace(in.OriginalExcerpt)
	sugg := strings.TrimSpace(in.SuggestedExcerpt)
	reason := strings.TrimSpace(in.Reason)

	if orig == "" || sugg == "" || orig == sugg ||
		utf8.RuneCountInString(orig) > maxErrataExcerptRunes ||
		utf8.RuneCountInString(sugg) > maxErrataExcerptRunes ||
		utf8.RuneCountInString(reason) > maxErrataReasonRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}

	if paraHash != "" {
		matched := false
		for _, anchor := range art.Paragraphs {
			if anchor.Hash == paraHash {
				matched = true
				break
			}
		}
		if !matched {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_paragraph_hash")
			return
		}
	}

	saved, err := h.Store.CreateErrata(r.Context(), api.CreateErrataInput{
		ArticleID:         articleID,
		RevisionNumber:    art.CurrentRevision,
		ProposerAccountID: p.AccountID,
		ProposerUID:       p.UID,
		ParagraphHash:     paraHash,
		OriginalExcerpt:   orig,
		SuggestedExcerpt:  sugg,
		Reason:            reason,
		Now:               clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	cards := h.fetchProfileMap(r.Context(), []string{p.AccountID})
	card, hasCard := cards[p.AccountID]
	h.Responder.Created(w, r, toErrataDTO(saved, toAuthorCard(card, hasCard)))
}

func (h Handlers) listErrata(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	articleID := strings.TrimSpace(r.PathValue("articleId"))
	art, err := h.Store.GetArticle(r.Context(), articleID)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	if !h.checkArticleReadable(w, r, viewer, art) {
		return
	}

	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_pagination", errs...)
		return
	}
	status := strings.ToLower(strings.TrimSpace(q.Get("status")))
	if status != "" && status != "all" && status != api.ErrataStatusPending && status != api.ErrataStatusAccepted && status != api.ErrataStatusRejected {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_status")
		return
	}

	var viewerAccountID string
	if viewer != nil {
		viewerAccountID = viewer.AccountID
	}
	isAuthor := viewerAccountID != "" && viewerAccountID == art.AuthorAccountID

	rows, total, err := h.Store.ListErrata(r.Context(), articleID, viewerAccountID, isAuthor, status, pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	proposerIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		proposerIDs = append(proposerIDs, row.ProposerAccountID)
	}
	cards := h.fetchProfileMap(r.Context(), proposerIDs)
	items := make([]ErrataDTO, 0, len(rows))
	for _, row := range rows {
		card, ok := cards[row.ProposerAccountID]
		items = append(items, toErrataDTO(row, toAuthorCard(card, ok)))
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

func (h Handlers) acceptErrata(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	articleID := strings.TrimSpace(r.PathValue("articleId"))
	errataID := strings.TrimSpace(r.PathValue("errataId"))

	var in AcceptErrataRequest
	if !decodeOptionalBody(h, w, r, &in) {
		return
	}
	reviewNote := strings.TrimSpace(in.ReviewNote)
	changeSummary := strings.TrimSpace(in.ChangeSummary)
	if utf8.RuneCountInString(reviewNote) > maxReviewNoteRunes || utf8.RuneCountInString(changeSummary) > maxChangeSummaryRune {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}

	art, err := h.Store.GetArticle(r.Context(), articleID)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	if art.AuthorAccountID != p.AccountID {
		h.writeErr(w, r, http.StatusForbidden, "articles.forbidden")
		return
	}

	errata, err := h.Store.GetErrata(r.Context(), articleID, errataID)
	if errors.Is(err, api.ErrErrataNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "articles.errata_not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	if errata.Status != api.ErrataStatusPending {
		h.writeErr(w, r, http.StatusConflict, "articles.errata_already_reviewed")
		return
	}

	applyReplacement := true
	if in.Apply != nil {
		applyReplacement = *in.Apply
	}

	acceptIn := api.AcceptErrataInput{
		ArticleID:        articleID,
		ErrataID:         errataID,
		ActorAccountID:   p.AccountID,
		ReviewNote:       reviewNote,
		ChangeSummary:    changeSummary,
		ApplyReplacement: applyReplacement,
		Now:              clock.Now(h.Clock).UnixMilli(),
	}

	if applyReplacement {
		updatedContent, applyErr := h.processor().ApplyErrata(
			art.Format,
			art.Markdown,
			art.ASTBlocks,
			errata.ParagraphHash,
			errata.OriginalExcerpt,
			errata.SuggestedExcerpt,
		)
		if errors.Is(applyErr, api.ErrErrataExcerptNotFound) {
			h.writeErr(w, r, http.StatusConflict, "articles.errata_excerpt_mismatch")
			return
		}
		if applyErr != nil {
			h.writeRichtextError(w, r, applyErr)
			return
		}
		if errStatus, errCode, details := h.verifyEmbeds(r.Context(), p.AccountID, articleID, updatedContent.EmbeddedRefs); errCode != "" {
			h.writeErr(w, r, errStatus, errCode, details...)
			return
		}
		acceptIn.NewFormat = updatedContent.Format
		acceptIn.NewMarkdown = updatedContent.Markdown
		acceptIn.NewASTBlocks = updatedContent.ASTBlocks
		acceptIn.NewSanitizedHTML = updatedContent.SanitizedHTML
		acceptIn.NewWordCount = updatedContent.WordCount
		acceptIn.NewReadingTime = updatedContent.ReadingTimeSeconds
		acceptIn.NewTOC = updatedContent.TOC
		acceptIn.NewParagraphs = updatedContent.Paragraphs
		acceptIn.NewEmbeddedRefs = updatedContent.EmbeddedRefs
		acceptIn.NewImageKeys = updatedContent.ImageKeys
	}

	savedErrata, savedArticle, savedRev, err := h.Store.AcceptErrata(r.Context(), acceptIn)
	switch {
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "articles.forbidden")
		return
	case errors.Is(err, api.ErrErrataNotFound):
		h.writeErr(w, r, http.StatusNotFound, "articles.errata_not_found")
		return
	case errors.Is(err, api.ErrErrataAlreadyReviewed):
		h.writeErr(w, r, http.StatusConflict, "articles.errata_already_reviewed")
		return
	case errors.Is(err, api.ErrAssetOwnershipMismatch):
		h.writeErr(w, r, http.StatusForbidden, "articles.asset_ownership_mismatch")
		return
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}

	cards := h.fetchProfileMap(r.Context(), []string{savedArticle.AuthorAccountID, savedErrata.ProposerAccountID})
	disclosures := h.fetchDisclosures(r.Context(), []string{savedArticle.ArticleID})
	authorCard, hasAuthor := cards[savedArticle.AuthorAccountID]
	propCard, hasProp := cards[savedErrata.ProposerAccountID]
	embeds := h.hydrateEmbeds(r.Context(), p.AccountID, savedArticle.EmbeddedRefs)

	var revDTO *RevisionDetailDTO
	if savedRev != nil {
		d := toRevisionDetail(*savedRev)
		revDTO = &d
	}
	h.Responder.OK(w, r, AcceptErrataResponseDTO{
		Errata:   toErrataDTO(savedErrata, toAuthorCard(propCard, hasProp)),
		Article:  toArticleDetail(savedArticle, toAuthorCard(authorCard, hasAuthor), embeds, disclosures["article:"+savedArticle.ArticleID]),
		Revision: revDTO,
	})
}

func (h Handlers) rejectErrata(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	articleID := strings.TrimSpace(r.PathValue("articleId"))
	errataID := strings.TrimSpace(r.PathValue("errataId"))

	var in RejectErrataRequest
	if !decodeOptionalBody(h, w, r, &in) {
		return
	}
	reviewNote := strings.TrimSpace(in.ReviewNote)
	if utf8.RuneCountInString(reviewNote) > maxReviewNoteRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}

	saved, err := h.Store.RejectErrata(r.Context(), api.RejectErrataInput{
		ArticleID:      articleID,
		ErrataID:       errataID,
		ActorAccountID: p.AccountID,
		ReviewNote:     reviewNote,
		Now:            clock.Now(h.Clock).UnixMilli(),
	})
	switch {
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "articles.forbidden")
	case errors.Is(err, api.ErrErrataNotFound):
		h.writeErr(w, r, http.StatusNotFound, "articles.errata_not_found")
	case errors.Is(err, api.ErrErrataAlreadyReviewed):
		h.writeErr(w, r, http.StatusConflict, "articles.errata_already_reviewed")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
	default:
		cards := h.fetchProfileMap(r.Context(), []string{saved.ProposerAccountID})
		propCard, hasProp := cards[saved.ProposerAccountID]
		h.Responder.OK(w, r, toErrataDTO(saved, toAuthorCard(propCard, hasProp)))
	}
}
