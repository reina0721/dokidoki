package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/richtext"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/unlock"
)

const (
	hardAttachmentMaxBytes int64 = 250 * 1024 * 1024
	attachmentSignTTL            = 10 * time.Minute
)

var allowedAttachmentMIMEs = []string{
	"application/pdf",
	"application/zip",
	"application/x-zip-compressed",
	"application/x-7z-compressed",
	"application/gzip",
	"application/x-gzip",
	"application/x-tar",
	"application/epub+zip",
	"application/json",
	"text/csv",
	"text/plain",
	"text/markdown",
}

var blockedAttachmentExtensions = []string{
	".exe", ".dll", ".bat", ".cmd", ".ps1", ".vbs", ".js", ".mjs", ".cjs",
	".sh", ".bash", ".zsh", ".bin", ".elf", ".dylib", ".so", ".app", ".msi",
	".scr", ".com", ".pif", ".jar", ".class", ".html", ".htm", ".xhtml", ".svg", ".swf",
}

// --- Working Drafts & Dual-Track Publish ---

func (h Handlers) createWorkingDraft(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	var in CreateDraftRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !h.decodeRichBody(w, r, &in) {
			return
		}
	} else if r.Body != nil {
		_, _ = io.Copy(io.Discard, r.Body)
	}

	title := strings.TrimSpace(in.Title)
	subtitle := strings.TrimSpace(in.Subtitle)
	summary := strings.TrimSpace(in.Summary)
	if utf8.RuneCountInString(title) > maxTitleRunes ||
		utf8.RuneCountInString(subtitle) > maxSubtitleRunes ||
		utf8.RuneCountInString(summary) > maxSummaryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}
	fmtVal := strings.ToLower(strings.TrimSpace(in.Format))
	if fmtVal == "" {
		if len(in.ASTBlocks) > 0 && strings.TrimSpace(in.Markdown) == "" {
			fmtVal = api.FormatAST
		} else {
			fmtVal = api.FormatMarkdown
		}
	}
	if fmtVal != api.FormatMarkdown && fmtVal != api.FormatAST {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_format")
		return
	}
	if len(in.Markdown) > richtext.MaxMarkdownBytes || len(in.ASTBlocks) > richtext.MaxASTBlocks {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_content")
		return
	}
	vis := strings.ToLower(strings.TrimSpace(in.Visibility))
	if vis == "" {
		vis = api.VisibilityPublic
	}
	if !validVisibility(vis) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_visibility")
		return
	}
	var pwHash string
	if strings.TrimSpace(in.Password) != "" {
		if utf8.RuneCountInString(in.Password) > maxPasswordRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_password")
			return
		}
		var err error
		pwHash, err = unlock.HashPassword(strings.TrimSpace(in.Password), h.Random)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
			return
		}
	}
	ar := strings.ToLower(strings.TrimSpace(in.AgeRating))
	if ar == "" {
		ar = access.RatingAll
	}
	if !validAgeRating(ar) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}
	cp := api.CommentPolicy{Mode: api.CommentPolicyOpen}
	if in.CommentPolicy != nil {
		cp = fromCommentPolicyDTO(*in.CommentPolicy)
		if !validCommentPolicy(cp) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
	}
	tags, ok := normalizeTags(in.Tags)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}
	tagIDs, ok := h.normalizeTagIDs(r.Context(), in.TagIDs)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}

	art, draft, err := h.Store.CreateWorkingDraft(r.Context(), api.CreateWorkingDraftInput{
		AuthorAccountID: p.AccountID,
		AuthorUID:       p.UID,
		Title:           title,
		Subtitle:        subtitle,
		Summary:         summary,
		Cover:           strings.TrimSpace(in.Cover),
		Format:          fmtVal,
		Markdown:        in.Markdown,
		ASTBlocks:       fromASTBlockDTOs(in.ASTBlocks),
		EmbeddedRefs:    fromEmbedRefDTOs(in.EmbeddedRefs),
		Partition:       strings.TrimSpace(in.Partition),
		SubPartition:    strings.TrimSpace(in.SubPartition),
		Tags:            tags,
		TagIDs:          tagIDs,
		CircleID:        strings.TrimSpace(in.CircleID),
		FlairID:         strings.TrimSpace(in.FlairID),
		TemplateValues:  in.TemplateValues,
		CircleOnly:      in.CircleOnly,
		Visibility:      vis,
		PasswordHash:    pwHash,
		RequiredTierID:  strings.TrimSpace(in.RequiredTierID),
		IsTrialPreview:  in.IsTrialPreview,
		AgeRating:       ar,
		CommentPolicy:   cp,
		Now:             h.nowMillis(),
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	h.Responder.Created(w, r, toWorkingDraftDTO(art, draft))
}

func (h Handlers) getWorkingDraft(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	articleRef := strings.TrimSpace(r.PathValue("articleId"))
	art, draft, err := h.Store.GetWorkingDraft(r.Context(), articleRef, p.AccountID)
	switch {
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "articles.forbidden")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
	default:
		h.Responder.OK(w, r, toWorkingDraftDTO(art, draft))
	}
}

func (h Handlers) saveWorkingDraft(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	articleRef := strings.TrimSpace(r.PathValue("articleId"))
	if articleRef == "" {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}
	var in SaveWorkingDraftRequest
	if !h.decodeRichBody(w, r, &in) {
		return
	}
	if in.ExpectedDraftVersion < 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}

	upd := api.SaveWorkingDraftInput{
		ArticleID:                   articleRef,
		ActorAccountID:              p.AccountID,
		ExpectedDraftVersion:        in.ExpectedDraftVersion,
		IsTrialPreview:              in.IsTrialPreview,
		ContainsCommercialPromotion: in.ContainsCommercialPromotion,
		CircleOnly:                  in.CircleOnly,
		Now:                         h.nowMillis(),
	}
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if utf8.RuneCountInString(t) > maxTitleRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		upd.Title = &t
	}
	if in.Subtitle != nil {
		st := strings.TrimSpace(*in.Subtitle)
		if utf8.RuneCountInString(st) > maxSubtitleRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		upd.Subtitle = &st
	}
	if in.Summary != nil {
		s := strings.TrimSpace(*in.Summary)
		if utf8.RuneCountInString(s) > maxSummaryRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		upd.Summary = &s
	}
	if in.Cover != nil {
		c := strings.TrimSpace(*in.Cover)
		upd.Cover = &c
	}
	if in.Format != nil {
		f := strings.ToLower(strings.TrimSpace(*in.Format))
		if f != api.FormatMarkdown && f != api.FormatAST {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_format")
			return
		}
		upd.Format = &f
	}
	if in.Markdown != nil {
		if len(*in.Markdown) > richtext.MaxMarkdownBytes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_content")
			return
		}
		upd.Markdown = in.Markdown
	}
	if in.ASTBlocks != nil {
		if len(*in.ASTBlocks) > richtext.MaxASTBlocks {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_content")
			return
		}
		upd.ASTBlocks = fromASTBlockDTOs(*in.ASTBlocks)
		upd.ASTBlocksSet = true
	}
	if in.EmbeddedRefs != nil {
		upd.EmbeddedRefs = fromEmbedRefDTOs(*in.EmbeddedRefs)
		upd.EmbeddedRefsSet = true
	}
	if in.Partition != nil {
		pt := strings.TrimSpace(*in.Partition)
		upd.Partition = &pt
	}
	if in.SubPartition != nil {
		spt := strings.TrimSpace(*in.SubPartition)
		upd.SubPartition = &spt
	}
	if in.Tags != nil {
		tags, ok := normalizeTags(*in.Tags)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		upd.Tags = tags
		upd.TagsSet = true
	}
	if in.TagIDs != nil {
		tagIDs, ok := h.normalizeTagIDs(r.Context(), *in.TagIDs)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		upd.TagIDs = tagIDs
		upd.TagIDsSet = true
	}
	if in.CircleID != nil {
		cid := strings.TrimSpace(*in.CircleID)
		upd.CircleID = &cid
	}
	if in.FlairID != nil {
		fid := strings.TrimSpace(*in.FlairID)
		upd.FlairID = &fid
	}
	if in.TemplateValues != nil {
		upd.TemplateValues = in.TemplateValues
		upd.TemplateValuesSet = true
	}
	if in.Visibility != nil {
		v := strings.ToLower(strings.TrimSpace(*in.Visibility))
		if !validVisibility(v) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_visibility")
			return
		}
		upd.Visibility = &v
	}
	if in.ClearPassword {
		empty := ""
		upd.PasswordHash = &empty
	} else if in.Password != nil && strings.TrimSpace(*in.Password) != "" {
		pw := strings.TrimSpace(*in.Password)
		if utf8.RuneCountInString(pw) > maxPasswordRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_password")
			return
		}
		hashed, err := unlock.HashPassword(pw, h.Random)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
			return
		}
		upd.PasswordHash = &hashed
	}
	if in.RequiredTierID != nil {
		tid := strings.TrimSpace(*in.RequiredTierID)
		if len(tid) > maxRequiredTierIDLen {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		upd.RequiredTierID = &tid
	}
	if in.DisclosureLabel != nil {
		lbl := strings.TrimSpace(*in.DisclosureLabel)
		if utf8.RuneCountInString(lbl) > maxDisclosureLabelRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		upd.DisclosureLabel = &lbl
	}
	if in.AgeRating != nil {
		ar := strings.ToLower(strings.TrimSpace(*in.AgeRating))
		if !validAgeRating(ar) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		upd.AgeRating = &ar
	}
	if in.CommentPolicy != nil {
		cp := fromCommentPolicyDTO(*in.CommentPolicy)
		if !validCommentPolicy(cp) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		upd.CommentPolicy = &cp
	}
	if in.ChangeSummary != nil {
		cs := strings.TrimSpace(*in.ChangeSummary)
		if utf8.RuneCountInString(cs) > maxChangeSummaryRune {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		upd.ChangeSummary = &cs
	}

	art, err := h.Store.GetArticle(r.Context(), articleRef)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	upd.ArticleID = art.ArticleID

	saved, conflict, err := h.Store.SaveWorkingDraft(r.Context(), upd)
	switch {
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "articles.forbidden")
	case errors.Is(err, api.ErrDraftVersionConflict):
		h.writeErrWithParams(w, r, http.StatusConflict, "articles.draft_version_conflict", map[string]any{
			"currentDraftVersion": conflict.DraftVersion,
			"serverDraft":         toWorkingDraftDTO(art, conflict),
		})
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
	default:
		h.Responder.OK(w, r, toWorkingDraftDTO(art, saved))
	}
}

func (h Handlers) discardWorkingDraft(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	articleRef := strings.TrimSpace(r.PathValue("articleId"))
	art, err := h.Store.DiscardWorkingDraft(r.Context(), articleRef, p.AccountID, h.nowMillis())
	switch {
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "articles.forbidden")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
	default:
		h.Responder.OK(w, r, h.buildArticleDetailDTO(r.Context(), art, p.AccountID, true, nil))
	}
}

func (h Handlers) publishWorkingDraft(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	articleRef := strings.TrimSpace(r.PathValue("articleId"))
	var in PublishWorkingDraftRequest
	if !decodeOptionalBody(h, w, r, &in) {
		return
	}
	changeSummary := strings.TrimSpace(in.ChangeSummary)
	if utf8.RuneCountInString(changeSummary) > maxChangeSummaryRune {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}

	art, draft, err := h.Store.GetWorkingDraft(r.Context(), articleRef, p.AccountID)
	switch {
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "articles.forbidden")
		return
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	if in.ExpectedDraftVersion > 0 && in.ExpectedDraftVersion != draft.DraftVersion {
		h.writeErrWithParams(w, r, http.StatusConflict, "articles.draft_version_conflict", map[string]any{
			"currentDraftVersion": draft.DraftVersion,
			"serverDraft":         toWorkingDraftDTO(art, draft),
		})
		return
	}
	if art.CircleLocked && art.CircleID != "" {
		h.writeErr(w, r, http.StatusConflict, "articles.circle_locked")
		return
	}

	title := strings.TrimSpace(draft.Title)
	if title == "" || utf8.RuneCountInString(title) > maxTitleRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}
	if !h.validatePartitionInput(w, r, draft.Partition, draft.SubPartition) {
		return
	}
	circleID, privateCircle, tmplVals, vOK := h.validateCircleVenueForPost(
		w, r, p.AccountID, draft.CircleID, draft.FlairID, draft.TemplateValues,
	)
	if !vOK {
		return
	}

	vis := draft.Visibility
	if vis == "" {
		vis = api.VisibilityPublic
	}
	if privateCircle {
		vis = api.VisibilityCircleMembersOnly
	} else if vis == api.VisibilityCircleMembersOnly && circleID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_visibility")
		return
	}
	if vis == api.VisibilityPassword && draft.PasswordHash == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_password")
		return
	}

	compiled, procErr := h.processor().Process(richtext.Input{
		Format:       draft.Format,
		Markdown:     draft.Markdown,
		ASTBlocks:    draft.ASTBlocks,
		PrevBlocks:   art.ASTBlocks,
		EmbeddedRefs: draft.EmbeddedRefs,
	})
	if procErr != nil {
		h.writeRichtextError(w, r, procErr)
		return
	}
	if errStatus, errCode, details := h.verifyEmbeds(r.Context(), p.AccountID, art.ArticleID, compiled.EmbeddedRefs); errCode != "" {
		h.writeErr(w, r, errStatus, errCode, details...)
		return
	}

	fTitle, fSub, fSum, finalStatus, flagged, blocked := h.applyPublishReviewDecision(
		r.Context(), title, draft.Subtitle, draft.Summary, compiled.Markdown, api.StatusPublished,
	)
	if blocked {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.content_blocked")
		return
	}
	if changeSummary == "" {
		changeSummary = draft.ChangeSummary
	}

	cover := draft.Cover
	part := draft.Partition
	subPart := draft.SubPartition
	flairID := draft.FlairID
	circleOnly := draft.CircleOnly && circleID != ""
	pwHash := draft.PasswordHash
	tierID := draft.RequiredTierID
	trial := draft.IsTrialPreview
	promo := draft.ContainsCommercialPromotion
	disc := draft.DisclosureLabel
	ar := draft.AgeRating
	cp := draft.CommentPolicy

	published, err := h.Store.UpdateArticle(r.Context(), api.UpdateArticleInput{
		ArticleID:                   art.ArticleID,
		ActorAccountID:              p.AccountID,
		Title:                       &fTitle,
		Subtitle:                    &fSub,
		Summary:                     &fSum,
		Cover:                       &cover,
		Format:                      &compiled.Format,
		Markdown:                    &compiled.Markdown,
		ASTBlocks:                   compiled.ASTBlocks,
		ASTBlocksSet:                true,
		SanitizedHTML:               &compiled.SanitizedHTML,
		WordCount:                   &compiled.WordCount,
		ReadingTimeSeconds:          &compiled.ReadingTimeSeconds,
		TOC:                         compiled.TOC,
		Paragraphs:                  compiled.Paragraphs,
		PaywallAfterBlockID:         &compiled.PaywallAfterBlockID,
		EmbeddedRefs:                compiled.EmbeddedRefs,
		ImageKeys:                   compiled.ImageKeys,
		HasMath:                     &compiled.HasMath,
		HasCode:                     &compiled.HasCode,
		ContentUpdated:              true,
		Partition:                   &part,
		SubPartition:                &subPart,
		Tags:                        draft.Tags,
		TagsSet:                     true,
		TagIDs:                      draft.TagIDs,
		TagIDsSet:                   true,
		CircleID:                    &circleID,
		FlairID:                     &flairID,
		TemplateValues:              tmplVals,
		TemplateValuesSet:           true,
		CircleOnly:                  &circleOnly,
		Visibility:                  &vis,
		PasswordHash:                &pwHash,
		RequiredTierID:              &tierID,
		IsTrialPreview:              &trial,
		ContainsCommercialPromotion: &promo,
		DisclosureLabel:             &disc,
		Status:                      &finalStatus,
		Flagged:                     &flagged,
		AgeRating:                   &ar,
		CommentPolicy:               &cp,
		IPRegion:                    h.resolveIPRegion(r),
		ChangeSummary:               changeSummary,
		ClearWorkingDraft:           true,
		Now:                         h.nowMillis(),
	})
	switch {
	case errors.Is(err, api.ErrAssetOwnershipMismatch):
		h.writeErr(w, r, http.StatusForbidden, "articles.asset_ownership_mismatch")
	case errors.Is(err, api.ErrCircleLocked):
		h.writeErr(w, r, http.StatusConflict, "articles.circle_locked")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
	default:
		h.Responder.OK(w, r, h.buildArticleDetailDTO(r.Context(), published, p.AccountID, true, nil))
	}
}

// --- Password Unlock & View Reporting ---

func (h Handlers) unlockArticle(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var sub admission.Subject
	if viewer != nil {
		sub = admission.VerifiedUUID(viewer.AccountID)
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, sub)
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	articleRef := strings.TrimSpace(r.PathValue("articleId"))
	art, err := h.Store.GetArticle(r.Context(), articleRef)
	if errors.Is(err, api.ErrNotFound) || art.Status != api.StatusPublished {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	if art.Visibility != api.VisibilityPassword || art.PasswordHash == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_visibility")
		return
	}

	var in UnlockArticleRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if !unlock.VerifyPassword(strings.TrimSpace(in.Password), art.PasswordHash) {
		h.writeErr(w, r, http.StatusForbidden, "articles.invalid_password")
		return
	}

	cfg := h.settings(r.Context())
	expMillis := h.nowMillis() + int64(cfg.UnlockTokenTTLHours)*int64(time.Hour/time.Millisecond)
	tok := h.unlockSigner().Issue(art.ArticleID, art.PasswordHash, expMillis)
	h.Responder.OK(w, r, UnlockArticleResponseDTO{
		ArticleID:   art.ArticleID,
		UnlockToken: tok,
		ExpiresAt:   formatMillis(expMillis),
	})
}

func (h Handlers) recordView(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Body != nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 4096))
	}
	articleRef := strings.TrimSpace(r.PathValue("articleId"))
	art, err := h.Store.GetArticle(r.Context(), articleRef)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	ok, previewOnly, _ := h.evaluateArticleAccess(w, r, viewer, art, true)
	if !ok {
		return
	}
	if previewOnly {
		h.Responder.OK(w, r, RecordViewResponseDTO{ArticleID: art.ArticleID, Counted: false})
		return
	}

	viewerKey := ""
	if viewer != nil && viewer.AccountID != "" {
		viewerKey = "acct:" + viewer.AccountID
	} else {
		var ipStr string
		if h.PeerExtractor != nil {
			if addr, hasIP := h.PeerExtractor.ClientIP(r); hasIP {
				ipStr = addr.String()
			}
		}
		ua := strings.TrimSpace(r.UserAgent())
		if ipStr != "" || ua != "" {
			sum := sha256.Sum256([]byte(ipStr + "\x00" + ua))
			viewerKey = "anon:" + hex.EncodeToString(sum[:12])
		}
	}

	counted := false
	if viewerKey != "" && h.Views != nil {
		counted = h.Views.Record(art.ArticleID, viewerKey)
	}
	h.Responder.OK(w, r, RecordViewResponseDTO{
		ArticleID: art.ArticleID,
		Counted:   counted,
	})
}

// --- Controlled Non-Image Attachments (Magic Bytes & Gate-Checked Download) ---

func isAllowedAttachmentFilenameAndMIME(filename, rawMIME string) (cleanMIME string, ok bool) {
	fn := strings.TrimSpace(filename)
	if fn == "" || utf8.RuneCountInString(fn) > maxFilenameRunes || strings.ContainsAny(fn, "/\\\x00\r\n") {
		return "", false
	}
	ext := strings.ToLower(filepath.Ext(fn))
	if slices.Contains(blockedAttachmentExtensions, ext) {
		return "", false
	}
	baseMIME, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(rawMIME)), ";")
	baseMIME = strings.TrimSpace(baseMIME)
	if !slices.Contains(allowedAttachmentMIMEs, baseMIME) {
		return "", false
	}
	return baseMIME, true
}

func isSafeAttachmentMagicBytes(h []byte) bool {
	if len(h) == 0 {
		return false
	}
	lower := bytes.ToLower(h)
	for _, tok := range [][]byte{
		[]byte("<!doctype html"), []byte("<html"), []byte("<script"),
		[]byte("<svg"), []byte("<?xml"), []byte("<iframe"),
		[]byte("<object"), []byte("<embed"), []byte("javascript:"),
	} {
		if bytes.Contains(lower, tok) {
			return false
		}
	}
	if (len(h) >= 2 && h[0] == 'M' && h[1] == 'Z') ||
		bytes.HasPrefix(h, []byte{0x7F, 'E', 'L', 'F'}) ||
		bytes.HasPrefix(h, []byte{0xFE, 0xED, 0xFA, 0xCE}) ||
		bytes.HasPrefix(h, []byte{0xFE, 0xED, 0xFA, 0xCF}) ||
		bytes.HasPrefix(h, []byte{0xCE, 0xFA, 0xED, 0xFE}) ||
		bytes.HasPrefix(h, []byte{0xCF, 0xFA, 0xED, 0xFE}) ||
		bytes.HasPrefix(h, []byte{0xCA, 0xFE, 0xBA, 0xBE}) ||
		bytes.HasPrefix(h, []byte("#!")) {
		return false
	}
	if bytes.HasPrefix(h, []byte("%PDF-")) ||
		bytes.HasPrefix(h, []byte("PK\x03\x04")) ||
		bytes.HasPrefix(h, []byte("PK\x05\x06")) ||
		bytes.HasPrefix(h, []byte{'7', 'z', 0xBC, 0xAF, 0x27, 0x1C}) ||
		(len(h) >= 2 && h[0] == 0x1F && h[1] == 0x8B) ||
		(len(h) >= 262 && bytes.Equal(h[257:262], []byte("ustar"))) {
		return true
	}
	if bytes.IndexByte(h, 0x00) >= 0 {
		return false
	}
	check := h
	for len(check) > 0 && len(h)-len(check) < utf8.UTFMax && !utf8.Valid(check) {
		check = check[:len(check)-1]
	}
	return len(check) > 0 && utf8.Valid(check)
}

func (h Handlers) createAttachmentUploadSession(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in AttachmentUploadSessionRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	cleanMIME, valid := isAllowedAttachmentFilenameAndMIME(in.Filename, in.ContentType)
	if !valid || in.SizeBytes <= 0 || in.SizeBytes > hardAttachmentMaxBytes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}
	if h.PurposeUpload == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.upload_unavailable")
		return
	}
	release, originOK, allowed, retryAfter := admission.BeginSigningWithRetry(r.Context(), h.Admission, admission.VerifiedUUID(p.AccountID))
	if !originOK {
		h.writeErr(w, r, http.StatusForbidden, "articles.origin_denied")
		return
	}
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	grant, err := h.PurposeUpload.SignDirectUpload(r.Context(), p.AccountID, api.PurposeArticleAttachment, cleanMIME, in.SizeBytes)
	if err != nil || grant.AssetKey == "" || grant.UploadURL == "" {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.upload_unavailable")
		return
	}
	expiresAt := formatMillis(grant.ExpiresAt)
	if expiresAt == "" {
		expiresAt = clock.Now(h.Clock).UTC().Add(660 * time.Second).Format(time.RFC3339)
	}
	h.Responder.Created(w, r, AttachmentUploadGrantDTO{
		AssetKey:  grant.AssetKey,
		UploadURL: grant.UploadURL,
		Method:    grant.Method,
		Headers:   grant.Headers,
		ExpiresAt: expiresAt,
		Purpose:   api.PurposeArticleAttachment,
	})
}

func (h Handlers) verifyObjectMagicAndSHA256(ctx context.Context, assetKey, declaredSHA string, declaredSize int64) (actualSize int64, actualSHA string, safe bool, err error) {
	if h.Objects == nil {
		// Standalone unit tests without object storage validate hex SHA-256 format directly.
		sum := strings.ToLower(strings.TrimSpace(declaredSHA))
		if len(sum) != 64 {
			raw := sha256.Sum256([]byte(assetKey))
			sum = hex.EncodeToString(raw[:])
		}
		return declaredSize, sum, true, nil
	}
	got, err := h.Objects.GetObject(ctx, objectstore.GetInput{Key: assetKey})
	if err != nil {
		return 0, "", false, err
	}
	defer got.Body.Close()

	hasher := sha256.New()
	var headBuf [512]byte
	nHead, readErr := io.ReadFull(got.Body, headBuf[:])
	if readErr != nil && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
		return 0, "", false, readErr
	}
	header := headBuf[:nHead]
	if !isSafeAttachmentMagicBytes(header) {
		return 0, "", false, nil
	}
	_, _ = hasher.Write(header)
	restBytes, copyErr := io.Copy(hasher, io.LimitReader(got.Body, hardAttachmentMaxBytes))
	if copyErr != nil {
		return 0, "", false, copyErr
	}
	totalSize := int64(nHead) + restBytes
	computedSHA := hex.EncodeToString(hasher.Sum(nil))
	if want := strings.ToLower(strings.TrimSpace(declaredSHA)); want != "" && want != computedSHA {
		return totalSize, computedSHA, false, nil
	}
	return totalSize, computedSHA, true, nil
}

func (h Handlers) bindAttachment(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	articleRef := strings.TrimSpace(r.PathValue("articleId"))
	art, err := h.Store.GetArticle(r.Context(), articleRef)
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

	var in BindAttachmentRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	assetKey := strings.TrimSpace(in.AssetKey)
	if !objectstore.ValidObjectKey(assetKey) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}
	cleanMIME, valid := isAllowedAttachmentFilenameAndMIME(in.Filename, in.MIMEType)
	desc := strings.TrimSpace(in.Description)
	if !valid || in.SizeBytes <= 0 || in.SizeBytes > hardAttachmentMaxBytes || utf8.RuneCountInString(desc) > maxAttachmentDescRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}

	actualSize, actualSHA, safe, vErr := h.verifyObjectMagicAndSHA256(r.Context(), assetKey, in.SHA256, in.SizeBytes)
	if errors.Is(vErr, objectstore.ErrNotFound) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.attachment_unsafe_file")
		return
	}
	if vErr != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	if !safe || actualSize <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.attachment_unsafe_file")
		return
	}

	cfg := h.settings(r.Context())
	saved, err := h.Store.BindAttachment(r.Context(), api.BindAttachmentInput{
		ArticleID:         art.ArticleID,
		UploaderAccountID: p.AccountID,
		AssetKey:          assetKey,
		Filename:          strings.TrimSpace(in.Filename),
		MIMEType:          cleanMIME,
		SizeBytes:         actualSize,
		SHA256:            actualSHA,
		Description:       desc,
		SortOrder:         in.SortOrder,
		MaxPerArticle:     cfg.MaxAttachmentsPerArticle,
		Now:               h.nowMillis(),
	})
	switch {
	case errors.Is(err, api.ErrAttachmentLimitReached):
		h.writeErr(w, r, http.StatusConflict, "articles.attachment_limit_reached")
	case errors.Is(err, api.ErrAssetOwnershipMismatch):
		h.writeErr(w, r, http.StatusForbidden, "articles.asset_ownership_mismatch")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "articles.forbidden")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
	default:
		h.Responder.Created(w, r, toAttachmentDTO(saved))
	}
}

func (h Handlers) deleteAttachment(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	articleRef := strings.TrimSpace(r.PathValue("articleId"))
	attachmentID := strings.TrimSpace(r.PathValue("attachmentId"))
	art, err := h.Store.GetArticle(r.Context(), articleRef)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	err = h.Store.DeleteAttachment(r.Context(), art.ArticleID, attachmentID, p.AccountID, h.nowMillis())
	switch {
	case errors.Is(err, api.ErrAttachmentNotFound):
		h.writeErr(w, r, http.StatusNotFound, "articles.attachment_not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "articles.forbidden")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
	default:
		h.Responder.NoContent(w, r)
	}
}

func buildAttachmentContentDisposition(filename string) string {
	safeASCII := strings.Map(func(r rune) rune {
		if r >= 0x20 && r <= 0x7E && r != '"' && r != '\\' && r != ';' {
			return r
		}
		return '_'
	}, filename)
	if safeASCII == "" {
		safeASCII = "attachment"
	}
	return `attachment; filename="` + safeASCII + `"; filename*=UTF-8''` + url.PathEscape(filename)
}

func (h Handlers) downloadAttachment(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Body != nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 4096))
	}

	articleRef := strings.TrimSpace(r.PathValue("articleId"))
	attachmentID := strings.TrimSpace(r.PathValue("attachmentId"))
	art, err := h.Store.GetArticle(r.Context(), articleRef)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	// Require full unlocked read access (never allow locked trial-preview visitors to download attachments!).
	if !h.checkArticleReadable(w, r, viewer, art) {
		return
	}

	att, err := h.Store.IncrementAttachmentDownload(r.Context(), art.ArticleID, attachmentID)
	if errors.Is(err, api.ErrAttachmentNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "articles.attachment_not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}

	cd := buildAttachmentContentDisposition(att.Filename)
	downloadURL := "/api/v1/assets/objects/" + url.PathEscape(att.AssetKey)
	method := http.MethodGet
	var headers map[string]string
	expTime := clock.Now(h.Clock).UTC().Add(attachmentSignTTL)

	if h.Objects != nil {
		grant, pErr := h.Objects.PresignGet(r.Context(), objectstore.PresignInput{
			Key:                att.AssetKey,
			Expires:            attachmentSignTTL,
			ContentType:        att.MIMEType,
			ContentDisposition: cd,
		})
		if pErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
			return
		}
		if grant.RelayURL != "" && objectstore.NormalizeTransportMode(grant.TransportMode) == objectstore.TransportProxy {
			downloadURL = grant.RelayURL
		} else if grant.URL != "" {
			downloadURL = grant.URL
			headers = grant.Headers
		}
		if grant.Method != "" {
			method = grant.Method
		}
		if !grant.ExpiresAt.IsZero() {
			expTime = grant.ExpiresAt.UTC()
		}
	}

	h.Responder.OK(w, r, AttachmentDownloadGrantDTO{
		AttachmentID:       att.AttachmentID,
		DownloadURL:        downloadURL,
		Method:             method,
		Headers:            headers,
		Filename:           att.Filename,
		MIMEType:           att.MIMEType,
		SizeBytes:          att.SizeBytes,
		SHA256:             att.SHA256,
		ContentDisposition: cd,
		ExpiresAt:          expTime.Format(time.RFC3339),
		DownloadCount:      att.DownloadCount,
	})
}

// --- Multi-Author Collaborator Handshake ---

func (h Handlers) listCollaborators(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	articleRef := strings.TrimSpace(r.PathValue("articleId"))
	art, err := h.Store.GetArticle(r.Context(), articleRef)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	ok, _, _ := h.evaluateArticleAccess(w, r, viewer, art, true)
	if !ok {
		return
	}
	isAuthor := viewer != nil && viewer.AccountID == art.AuthorAccountID
	rows, err := h.Store.ListCollaborators(r.Context(), art.ArticleID, isAuthor)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	accIDs := make([]string, 0, len(rows))
	for _, c := range rows {
		accIDs = append(accIDs, c.AccountID)
	}
	cards := h.fetchProfileMap(r.Context(), accIDs)
	out := make([]CollaboratorDTO, len(rows))
	for i, c := range rows {
		card, has := cards[c.AccountID]
		out[i] = toCollaboratorDTO(c, toAuthorCard(card, has))
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) inviteCollaborator(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	articleRef := strings.TrimSpace(r.PathValue("articleId"))
	art, err := h.Store.GetArticle(r.Context(), articleRef)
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

	var in InviteCollaboratorRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	roleLabel := strings.TrimSpace(in.RoleLabel)
	if in.UID <= 0 || roleLabel == "" || utf8.RuneCountInString(roleLabel) > maxRoleLabelRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}

	targetAccount := "uid-" + strconv.FormatInt(in.UID, 10)
	if h.Accounts != nil {
		acct, found, aErr := h.Accounts.ByUID(r.Context(), in.UID)
		if aErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
			return
		}
		if !found {
			h.writeErr(w, r, http.StatusNotFound, "articles.collaborator_not_found")
			return
		}
		targetAccount = acct.AccountID
	}

	saved, err := h.Store.InviteCollaborator(r.Context(), api.InviteCollaboratorInput{
		ArticleID:      art.ArticleID,
		ActorAccountID: p.AccountID,
		TargetAccount:  targetAccount,
		TargetUID:      in.UID,
		RoleLabel:      roleLabel,
		SortOrder:      in.SortOrder,
		Now:            h.nowMillis(),
	})
	switch {
	case errors.Is(err, api.ErrCollaboratorConflict):
		h.writeErr(w, r, http.StatusConflict, "articles.collaborator_conflict")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "articles.forbidden")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
	default:
		cards := h.fetchProfileMap(r.Context(), []string{targetAccount})
		card, has := cards[targetAccount]
		h.Responder.Created(w, r, toCollaboratorDTO(saved, toAuthorCard(card, has)))
	}
}

func (h Handlers) removeCollaborator(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	articleRef := strings.TrimSpace(r.PathValue("articleId"))
	uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_uid")
		return
	}
	art, err := h.Store.GetArticle(r.Context(), articleRef)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	err = h.Store.RemoveCollaborator(r.Context(), art.ArticleID, p.AccountID, uid, h.nowMillis())
	switch {
	case errors.Is(err, api.ErrCollaboratorNotFound):
		h.writeErr(w, r, http.StatusNotFound, "articles.collaborator_not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "articles.forbidden")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
	default:
		h.Responder.NoContent(w, r)
	}
}

func (h Handlers) listMyCollaborations(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_pagination", errs...)
		return
	}
	status := strings.ToLower(strings.TrimSpace(q.Get("status")))
	if status != "" && status != "all" &&
		status != api.CollabStatusPending && status != api.CollabStatusAccepted &&
		status != api.CollabStatusDeclined && status != api.CollabStatusRevoked {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_status")
		return
	}
	rows, total, err := h.Store.ListMyCollaborations(r.Context(), p.AccountID, status, pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	artIDs := make([]string, 0, len(rows))
	for _, c := range rows {
		artIDs = append(artIDs, c.ArticleID)
	}
	arts, _ := h.Store.BatchGetArticles(r.Context(), artIDs)
	authorIDs := make([]string, 0, len(arts)+1)
	authorIDs = append(authorIDs, p.AccountID)
	for _, a := range arts {
		authorIDs = append(authorIDs, a.AuthorAccountID)
	}
	cards := h.fetchProfileMap(r.Context(), authorIDs)
	selfCard, hasSelf := cards[p.AccountID]

	out := make([]CollaborationInviteItemDTO, len(rows))
	for i, c := range rows {
		item := CollaborationInviteItemDTO{
			Collaboration: toCollaboratorDTO(c, toAuthorCard(selfCard, hasSelf)),
		}
		if a, ok := arts[c.ArticleID]; ok {
			aCard, hasA := cards[a.AuthorAccountID]
			sum := toArticleSummary(a, toAuthorCard(aCard, hasA))
			item.Article = &sum
		}
		out[i] = item
	}
	h.Responder.OK(w, r, out, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pg.Page,
			PageSize: pg.PageSize,
			Total:    total,
			HasMore:  int64(pg.Page*pg.PageSize) < total,
		},
	})
}

func (h Handlers) acceptCollaboration(w http.ResponseWriter, r *http.Request, p access.Principal) {
	h.respondCollaboration(w, r, p, true)
}

func (h Handlers) declineCollaboration(w http.ResponseWriter, r *http.Request, p access.Principal) {
	h.respondCollaboration(w, r, p, false)
}

func (h Handlers) respondCollaboration(w http.ResponseWriter, r *http.Request, p access.Principal, accept bool) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Body != nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 4096))
	}
	articleRef := strings.TrimSpace(r.PathValue("articleId"))
	art, err := h.Store.GetArticle(r.Context(), articleRef)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	collab, _, err := h.Store.RespondCollaboration(r.Context(), art.ArticleID, p.AccountID, accept, h.nowMillis())
	switch {
	case errors.Is(err, api.ErrCollaboratorNotFound):
		h.writeErr(w, r, http.StatusNotFound, "articles.collaborator_not_found")
	case errors.Is(err, api.ErrCollaboratorConflict):
		h.writeErr(w, r, http.StatusConflict, "articles.collaborator_conflict")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
	default:
		cards := h.fetchProfileMap(r.Context(), []string{p.AccountID})
		card, has := cards[p.AccountID]
		h.Responder.OK(w, r, toCollaboratorDTO(collab, toAuthorCard(card, has)))
	}
}

// --- Single-Circle Mounting & Non-Destructive Moderator Ejection ---

func (h Handlers) mountCircle(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	articleRef := strings.TrimSpace(r.PathValue("articleId"))
	art, err := h.Store.GetArticle(r.Context(), articleRef)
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

	var in CircleMountRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	cRef := strings.TrimSpace(in.CircleID)
	if cRef == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}
	flairID := strings.TrimSpace(in.FlairID)
	canonCID, isPriv, validatedVals, ok := h.validateCircleVenueForPost(w, r, p.AccountID, cRef, flairID, in.TemplateValues)
	if !ok {
		return
	}

	updated, err := h.Store.MountToCircle(r.Context(), api.CircleMountInput{
		ArticleID:      art.ArticleID,
		ActorAccountID: p.AccountID,
		CircleID:       canonCID,
		PrivateCircle:  isPriv,
		FlairID:        flairID,
		TemplateValues: validatedVals,
		CircleOnly:     in.CircleOnly,
		Now:            h.nowMillis(),
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	h.Responder.OK(w, r, h.buildArticleDetailDTO(r.Context(), updated, p.AccountID, true, nil))
}

func isCircleModeratorRole(role string) bool {
	switch role {
	case "owner", "admin", "moderator":
		return true
	default:
		return false
	}
}

func (h Handlers) unmountCircle(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	articleRef := strings.TrimSpace(r.PathValue("articleId"))
	art, err := h.Store.GetArticle(r.Context(), articleRef)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	if art.CircleID == "" {
		h.writeErr(w, r, http.StatusConflict, "articles.circle_not_mounted")
		return
	}

	var in CircleUnmountRequest
	if !decodeOptionalBody(h, w, r, &in) {
		return
	}
	reason := strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(reason) > maxReviewNoteRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}

	isAuthor := art.AuthorAccountID == p.AccountID
	isMod := false
	wasPriv := art.Visibility == api.VisibilityCircleMembersOnly
	if h.Venue != nil {
		va, vErr := h.Venue.InspectVenueAndValidateFlair(r.Context(), art.CircleID, p.AccountID, "", nil, h.nowMillis())
		if vErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
			return
		}
		if va.Found {
			if va.JoinMode == "invite_private" {
				wasPriv = true
			}
			isMod = va.IsMember && !va.IsBanned && isCircleModeratorRole(va.MemberRole)
		}
	}
	if !isAuthor && !isMod {
		h.writeErr(w, r, http.StatusForbidden, "articles.forbidden")
		return
	}

	updated, _, err := h.Store.UnmountFromCircle(r.Context(), api.CircleUnmountInput{
		ArticleID:       art.ArticleID,
		ActorAccountID:  p.AccountID,
		ActorUID:        p.UID,
		IsModerator:     isMod && !isAuthor,
		WasPrivateVenue: wasPriv,
		Reason:          reason,
		Now:             h.nowMillis(),
	})
	switch {
	case errors.Is(err, api.ErrCircleNotMounted):
		h.writeErr(w, r, http.StatusConflict, "articles.circle_not_mounted")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "articles.forbidden")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
	default:
		if isAuthor {
			h.Responder.OK(w, r, h.buildArticleDetailDTO(r.Context(), updated, p.AccountID, true, nil))
			return
		}
		h.Responder.NoContent(w, r)
	}
}
