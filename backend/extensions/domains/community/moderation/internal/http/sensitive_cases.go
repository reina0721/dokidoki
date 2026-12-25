package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
)

// --- 1. Sensitive Words Management ---

func (h Handlers) adminListSensitiveWords(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	page, pageSize, ok := h.parseOffsetPage(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	var enabledPtr *bool
	if raw := strings.ToLower(strings.TrimSpace(q.Get("enabled"))); raw != "" {
		switch raw {
		case "true", "1":
			v := true
			enabledPtr = &v
		case "false", "0":
			v := false
			enabledPtr = &v
		default:
			h.writeErr(w, r, http.StatusUnprocessableEntity, "moderation.invalid_input")
			return
		}
	}
	rows, total, err := h.Engine.ListSensitiveWords(r.Context(), api.SensitiveWordQuery{
		Tier:     q.Get("tier"),
		Category: q.Get("category"),
		Keyword:  q.Get("q"),
		Enabled:  enabledPtr,
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	items := make([]SensitiveWordDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toSensitiveWordDTO(row))
	}
	h.Responder.OK(w, r, items, pageMeta(page, pageSize, total))
}

func (h Handlers) adminCreateSensitiveWord(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID, admission.Guarded)
	if !ok {
		return
	}
	defer release()

	var req CreateSensitiveWordRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	now := h.nowMillis()
	if len(req.Items) > 0 {
		items := make([]api.SensitiveWordInput, 0, len(req.Items))
		for _, it := range req.Items {
			items = append(items, api.SensitiveWordInput{
				Word:        it.Word,
				Tier:        it.Tier,
				Category:    it.Category,
				Replacement: it.Replacement,
				Enabled:     it.Enabled,
				ActorID:     p.AccountID,
				Now:         now,
			})
		}
		created, updated, err := h.Engine.ImportSensitiveWords(r.Context(), items)
		if err != nil {
			h.writeEngineErr(w, r, err)
			return
		}
		h.Responder.Created(w, r, ImportSensitiveWordsDTO{Created: created, Updated: updated})
		return
	}

	saved, err := h.Engine.AddSensitiveWord(r.Context(), api.SensitiveWordInput{
		Word:        req.Word,
		Tier:        req.Tier,
		Category:    req.Category,
		Replacement: req.Replacement,
		Enabled:     req.Enabled,
		ActorID:     p.AccountID,
		Now:         now,
	})
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, toSensitiveWordDTO(saved))
}

func (h Handlers) adminImportSensitiveWords(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID, admission.Guarded)
	if !ok {
		return
	}
	defer release()

	var req ImportSensitiveWordsRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	now := h.nowMillis()
	items := make([]api.SensitiveWordInput, 0, len(req.Items))
	for _, it := range req.Items {
		items = append(items, api.SensitiveWordInput{
			Word:        it.Word,
			Tier:        it.Tier,
			Category:    it.Category,
			Replacement: it.Replacement,
			Enabled:     it.Enabled,
			ActorID:     p.AccountID,
			Now:         now,
		})
	}
	created, updated, err := h.Engine.ImportSensitiveWords(r.Context(), items)
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, ImportSensitiveWordsDTO{Created: created, Updated: updated})
}

func (h Handlers) adminUpdateSensitiveWord(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID, admission.Guarded)
	if !ok {
		return
	}
	defer release()

	wordID := strings.TrimSpace(r.PathValue("wordId"))
	var req UpdateSensitiveWordRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	updated, err := h.Engine.UpdateSensitiveWord(r.Context(), wordID, api.SensitiveWordPatch{
		Word:        req.Word,
		Tier:        req.Tier,
		Category:    req.Category,
		Replacement: req.Replacement,
		Enabled:     req.Enabled,
		ActorID:     p.AccountID,
		Now:         h.nowMillis(),
	})
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toSensitiveWordDTO(updated))
}

func (h Handlers) adminDeleteSensitiveWord(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID, admission.Guarded)
	if !ok {
		return
	}
	defer release()

	wordID := strings.TrimSpace(r.PathValue("wordId"))
	if err := h.Engine.DeleteSensitiveWord(r.Context(), wordID, p.AccountID); err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) adminTestSensitiveWords(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var req TestSensitiveWordsRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	res, err := h.Engine.DryRunSensitiveWords(r.Context(), req.Text)
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, SensitiveWordDryRunDTO{
		Original:      res.Original,
		Normalized:    res.Normalized,
		EffectiveTier: res.EffectiveTier,
		Sanitized:     res.Sanitized,
		MatchedWords:  res.MatchedWords,
		Categories:    res.Categories,
	})
}

// --- 2. Priority Cases Queue, Lease Lock, Adjudication & QA Sampling ---

func (h Handlers) adminListCases(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	page, pageSize, ok := h.parseOffsetPage(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	minPriority := 0
	if raw := strings.TrimSpace(q.Get("minPriority")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "moderation.invalid_input")
			return
		}
		minPriority = v
	}
	rows, total, err := h.Engine.ListCases(r.Context(), api.CaseQuery{
		Status:      q.Get("status"),
		TargetType:  q.Get("targetType"),
		MinPriority: minPriority,
		Query:       strings.TrimSpace(q.Get("q")),
		Sort:        q.Get("sort"),
		Page:        page,
		PageSize:    pageSize,
	})
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	items := make([]ModerationCaseDTO, 0, len(rows))
	for _, c := range rows {
		items = append(items, toCaseDTO(c))
	}
	h.Responder.OK(w, r, items, pageMeta(page, pageSize, total))
}

func (h Handlers) adminGetCaseDetail(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	detail, err := h.Engine.GetCaseDetail(r.Context(), r.PathValue("caseId"))
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	reps := make([]UserReportDTO, 0, len(detail.Reports))
	for _, rep := range detail.Reports {
		reps = append(reps, toUserReportDTO(rep))
	}
	acts := make([]ModerationActionDTO, 0, len(detail.Actions))
	for _, act := range detail.Actions {
		acts = append(acts, toActionDTO(act))
	}
	h.Responder.OK(w, r, CaseDetailDTO{
		Case:    toCaseDTO(detail.Case),
		Reports: reps,
		Actions: acts,
	})
}

func (h Handlers) adminClaimCase(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	claimed, err := h.Engine.ClaimCase(r.Context(), r.PathValue("caseId"), p.AccountID, h.nowMillis())
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toCaseDTO(claimed))
}

func (h Handlers) adminReleaseCase(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	released, err := h.Engine.ReleaseCase(r.Context(), r.PathValue("caseId"), p.AccountID, h.nowMillis())
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toCaseDTO(released))
}

func (h Handlers) adminResolveCase(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID, admission.Guarded)
	if !ok {
		return
	}
	defer release()

	var req ResolveCaseRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	resolved, err := h.Engine.ResolveCase(r.Context(), api.ResolveCaseInput{
		CaseID:          r.PathValue("caseId"),
		ReviewerID:      p.AccountID,
		ReviewerUID:     p.UID,
		Decision:        req.Decision,
		Reason:          req.Reason,
		ViolationClause: req.ViolationClause,
		Capability:      req.Capability,
		DurationSeconds: req.DurationSeconds,
		CreditDelta:     req.CreditDelta,
		Now:             h.nowMillis(),
	})
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toCaseDTO(resolved))
}

func (h Handlers) adminBatchResolveCases(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID, admission.Guarded)
	if !ok {
		return
	}
	defer release()

	var req BatchResolveCasesRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	outcome, err := h.Engine.BatchResolveCases(r.Context(), req.CaseIDs, api.ResolveCaseInput{
		ReviewerID:      p.AccountID,
		ReviewerUID:     p.UID,
		Decision:        req.Decision,
		Reason:          req.Reason,
		ViolationClause: req.ViolationClause,
		Capability:      req.Capability,
		DurationSeconds: req.DurationSeconds,
		CreditDelta:     req.CreditDelta,
		Now:             h.nowMillis(),
	})
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	succeeded := make([]ModerationCaseDTO, 0, len(outcome.Succeeded))
	for _, c := range outcome.Succeeded {
		succeeded = append(succeeded, toCaseDTO(c))
	}
	failed := make([]BatchResolveFailureDTO, 0, len(outcome.Failed))
	for _, f := range outcome.Failed {
		failed = append(failed, BatchResolveFailureDTO{CaseID: f.CaseID, Code: f.Code})
	}
	h.Responder.OK(w, r, BatchResolveDTO{Succeeded: succeeded, Failed: failed})
}

func (h Handlers) adminDrawQASamples(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var req DrawQASamplesRequest
	if !h.decodeOptionalBody(w, r, &req) {
		return
	}
	drawn, err := h.Engine.DrawQASamples(r.Context(), req.ReviewerAccountID, req.Rate, req.Limit, p.AccountID, h.nowMillis())
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	items := make([]QASampleDTO, 0, len(drawn))
	for _, s := range drawn {
		items = append(items, toQASampleDTO(s))
	}
	h.Responder.Created(w, r, items)
}

func (h Handlers) adminListQASamples(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	page, pageSize, ok := h.parseOffsetPage(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	rows, total, stats, err := h.Engine.ListQASamples(r.Context(), api.QASampleQuery{
		Status:           q.Get("status"),
		OriginalReviewer: q.Get("reviewerAccountId"),
		Verdict:          q.Get("verdict"),
		Page:             page,
		PageSize:         pageSize,
	})
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	items := make([]QASampleDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toQASampleDTO(row))
	}
	h.Responder.OK(w, r, QASamplesListDTO{
		Items: items,
		Stats: toQAStatsDTO(stats),
	}, pageMeta(page, pageSize, total))
}

func (h Handlers) adminReviewQASample(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var req ReviewQASampleRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	sample, stats, err := h.Engine.ReviewQASample(r.Context(), r.PathValue("sampleId"), p.AccountID, req.Verdict, req.Note, h.nowMillis())
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, ReviewQASampleDTO{
		Sample: toQASampleDTO(sample),
		Stats:  toQAStatsDTO(stats),
	})
}

// --- 3. User Reports ---

func (h Handlers) submitReport(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID, admission.Interaction)
	if !ok {
		return
	}
	defer release()

	var req SubmitReportRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	out, err := h.Engine.SubmitReport(r.Context(), api.SubmitReportInput{
		ReporterAccountID: p.AccountID,
		ReporterUID:       p.UID,
		TargetType:        req.TargetType,
		TargetID:          req.TargetID,
		ReasonCategory:    req.ReasonCategory,
		Description:       req.Description,
		EvidenceKeys:      req.EvidenceKeys,
		Now:               h.nowMillis(),
	})
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, SubmitReportDTO{
		Report:    toUserReportDTO(out.Report),
		CaseID:    out.Case.CaseID,
		Status:    out.Case.Status,
		Escalated: out.Escalated,
	})
}

func (h Handlers) listMyReports(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	page, pageSize, ok := h.parseOffsetPage(w, r)
	if !ok {
		return
	}
	rows, total, err := h.Engine.ListMyReports(r.Context(), p.AccountID, r.URL.Query().Get("status"), page, pageSize)
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	items := make([]MyReportDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, MyReportDTO{
			Report:         toUserReportDTO(row.Report),
			CaseStatus:     row.CaseStatus,
			CaseDecision:   row.CaseDecision,
			ResolutionNote: row.ResolutionNote,
			ResolvedAt:     row.ResolvedAt,
		})
	}
	h.Responder.OK(w, r, items, pageMeta(page, pageSize, total))
}
