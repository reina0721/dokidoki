package store

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
)

const (
	perReportPriorityWeight = 5
	escalationPriorityBoost = 50
)

// --- 1. Sensitive Words ---

func wordKeyOf(word string) string {
	return strings.ToLower(strings.TrimSpace(word))
}

func (s *ModerationStore) ListSensitiveWords(ctx context.Context, q api.SensitiveWordQuery) ([]api.SensitiveWord, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePage(q.Page, q.PageSize)
	var conds []datastore.Filter
	if q.Tier != "" {
		conds = append(conds, datastore.Eq("tier", q.Tier))
	}
	if q.Category != "" {
		conds = append(conds, datastore.Eq("category", q.Category))
	}
	if q.Enabled != nil {
		conds = append(conds, datastore.Eq("enabled", *q.Enabled))
	}
	if q.Keyword != "" {
		conds = append(conds, datastore.Contains("wordKey", strings.ToLower(q.Keyword), false))
	}
	filter := datastore.And(conds...)
	col := ds.Collection(colSensitiveWords)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []sensitiveWordDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("updatedAt"), datastore.Desc("wordId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.SensitiveWord, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPISensitiveWord(d))
	}
	return out, total, nil
}

func (s *ModerationStore) ListAllEnabledSensitiveWords(ctx context.Context) ([]api.SensitiveWord, error) {
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	var docs []sensitiveWordDoc
	if err := ds.Collection(colSensitiveWords).Find(ctx, datastore.Eq("enabled", true), datastore.FindOptions{}, &docs); err != nil {
		return nil, err
	}
	out := make([]api.SensitiveWord, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPISensitiveWord(d))
	}
	return out, nil
}

func (s *ModerationStore) CreateSensitiveWord(ctx context.Context, in api.SensitiveWordInput) (api.SensitiveWord, error) {
	ds, err := s.store()
	if err != nil {
		return api.SensitiveWord{}, err
	}
	now := s.nowMillis(in.Now)
	id, err := s.newID(now)
	if err != nil {
		return api.SensitiveWord{}, err
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	doc := sensitiveWordDoc{
		WordID:      id,
		WordKey:     wordKeyOf(in.Word),
		Word:        strings.TrimSpace(in.Word),
		Tier:        in.Tier,
		Category:    in.Category,
		Replacement: in.Replacement,
		Enabled:     enabled,
		CreatedBy:   in.ActorID,
		UpdatedBy:   in.ActorID,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := ds.Collection(colSensitiveWords).InsertOne(ctx, doc); err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) {
			return api.SensitiveWord{}, api.ErrDuplicateWord
		}
		return api.SensitiveWord{}, err
	}
	return toAPISensitiveWord(doc), nil
}

func (s *ModerationStore) BulkUpsertSensitiveWords(ctx context.Context, items []api.SensitiveWordInput) (int, int, error) {
	ds, err := s.store()
	if err != nil {
		return 0, 0, err
	}
	col := ds.Collection(colSensitiveWords)
	created := 0
	updated := 0
	for _, it := range items {
		now := s.nowMillis(it.Now)
		id, err := s.newID(now)
		if err != nil {
			return created, updated, err
		}
		enabled := true
		if it.Enabled != nil {
			enabled = *it.Enabled
		}
		wk := wordKeyOf(it.Word)
		res, err := col.UpdateOne(
			ctx,
			datastore.Eq("wordKey", wk),
			datastore.NewMutation().
				Set("word", strings.TrimSpace(it.Word)).
				Set("tier", it.Tier).
				Set("category", it.Category).
				Set("replacement", it.Replacement).
				Set("enabled", enabled).
				Set("updatedBy", it.ActorID).
				Set("updatedAt", now).
				SetOnInsert("wordId", id).
				SetOnInsert("wordKey", wk).
				SetOnInsert("createdBy", it.ActorID).
				SetOnInsert("createdAt", now),
			true,
		)
		if err != nil {
			return created, updated, err
		}
		if res.Upserted > 0 {
			created++
		} else {
			updated++
		}
	}
	return created, updated, nil
}

func (s *ModerationStore) UpdateSensitiveWord(ctx context.Context, wordID string, patch api.SensitiveWordPatch) (api.SensitiveWord, error) {
	ds, err := s.store()
	if err != nil {
		return api.SensitiveWord{}, err
	}
	now := s.nowMillis(patch.Now)
	mut := datastore.NewMutation().
		Set("updatedBy", patch.ActorID).
		Set("updatedAt", now)
	if patch.Word != nil {
		mut = mut.Set("word", *patch.Word).Set("wordKey", wordKeyOf(*patch.Word))
	}
	if patch.Tier != nil {
		mut = mut.Set("tier", *patch.Tier)
	}
	if patch.Category != nil {
		mut = mut.Set("category", *patch.Category)
	}
	if patch.Replacement != nil {
		mut = mut.Set("replacement", *patch.Replacement)
	}
	if patch.Enabled != nil {
		mut = mut.Set("enabled", *patch.Enabled)
	}
	var doc sensitiveWordDoc
	err = ds.Collection(colSensitiveWords).FindOneAndUpdate(
		ctx,
		datastore.Eq("wordId", wordID),
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&doc,
	)
	if err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.SensitiveWord{}, api.ErrNotFound
		}
		if errors.Is(err, datastore.ErrDuplicateKey) {
			return api.SensitiveWord{}, api.ErrDuplicateWord
		}
		return api.SensitiveWord{}, err
	}
	return toAPISensitiveWord(doc), nil
}

func (s *ModerationStore) DeleteSensitiveWord(ctx context.Context, wordID string) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	deleted, err := ds.Collection(colSensitiveWords).DeleteOne(ctx, datastore.Eq("wordId", wordID))
	if err != nil {
		return err
	}
	if deleted == 0 {
		return api.ErrNotFound
	}
	return nil
}

// --- 2 & 3. User Reports, Priority Cases, Atomic Lease Lock, Actions & QA Sampling ---

func (s *ModerationStore) SubmitReportAndMergeCase(
	ctx context.Context,
	report api.UserReport,
	snapshot content.ModerationSnapshot,
	basePriority int,
	escalationThreshold int,
	now int64,
) (api.SubmitReportOutcome, error) {
	ds, err := s.store()
	if err != nil {
		return api.SubmitReportOutcome{}, err
	}
	now = s.nowMillis(now)
	reportID, err := s.newID(now)
	if err != nil {
		return api.SubmitReportOutcome{}, err
	}

	var outcome api.SubmitReportOutcome
	err = s.withTx(ctx, func(tx context.Context) error {
		casesCol := ds.Collection(colCases)
		reportsCol := ds.Collection(colReports)

		var existing moderationCaseDoc
		findErr := casesCol.FindOne(tx, datastore.And(
			datastore.Eq("targetType", report.TargetType),
			datastore.Eq("targetId", report.TargetID),
			datastore.In("status", []string{api.CaseStatusOpen, api.CaseStatusInReview}),
		), datastore.FindOneOptions{}, &existing)

		if errors.Is(findErr, datastore.ErrNotFound) {
			caseID, idErr := s.newID(now)
			if idErr != nil {
				return idErr
			}
			escalated := escalationThreshold > 0 && 1 >= escalationThreshold
			priority := basePriority
			var escalatedAt int64
			if escalated {
				priority += escalationPriorityBoost
				escalatedAt = now
			}
			newCase := moderationCaseDoc{
				CaseID:           caseID,
				TargetType:       report.TargetType,
				TargetID:         report.TargetID,
				SubjectAccountID: snapshot.AuthorAccountID,
				SubjectUID:       snapshot.AuthorUID,
				Status:           api.CaseStatusOpen,
				PriorityScore:    priority,
				Escalated:        escalated,
				EscalatedAt:      escalatedAt,
				ReportCount:      1,
				ReasonCounts:     map[string]int64{report.ReasonCategory: 1},
				Snapshot:         fromSnapshot(snapshot),
				CreatedAt:        now,
				UpdatedAt:        now,
			}
			if insErr := casesCol.InsertOne(tx, newCase); insErr != nil {
				return insErr
			}
			repDoc := userReportDoc{
				ReportID:          reportID,
				CaseID:            caseID,
				ReporterAccountID: report.ReporterAccountID,
				ReporterUID:       report.ReporterUID,
				TargetType:        report.TargetType,
				TargetID:          report.TargetID,
				ReasonCategory:    report.ReasonCategory,
				Description:       report.Description,
				EvidenceKeys:      report.EvidenceKeys,
				CreatedAt:         now,
			}
			if insErr := reportsCol.InsertOne(tx, repDoc); insErr != nil {
				if errors.Is(insErr, datastore.ErrDuplicateKey) {
					return api.ErrDuplicateReport
				}
				return insErr
			}
			outcome = api.SubmitReportOutcome{
				Report:    toAPIReport(repDoc),
				Case:      toAPICase(newCase),
				Escalated: escalated,
			}
			return nil
		}
		if findErr != nil {
			return findErr
		}

		// Merge into existing open case; insert report first so unique (caseId, reporterAccountId) prevents duplicate spam.
		repDoc := userReportDoc{
			ReportID:          reportID,
			CaseID:            existing.CaseID,
			ReporterAccountID: report.ReporterAccountID,
			ReporterUID:       report.ReporterUID,
			TargetType:        report.TargetType,
			TargetID:          report.TargetID,
			ReasonCategory:    report.ReasonCategory,
			Description:       report.Description,
			EvidenceKeys:      report.EvidenceKeys,
			CreatedAt:         now,
		}
		if insErr := reportsCol.InsertOne(tx, repDoc); insErr != nil {
			if errors.Is(insErr, datastore.ErrDuplicateKey) {
				return api.ErrDuplicateReport
			}
			return insErr
		}

		nextCount := existing.ReportCount + 1
		newlyEscalated := !existing.Escalated && escalationThreshold > 0 && nextCount >= int64(escalationThreshold)
		priorityInc := perReportPriorityWeight
		if basePriority > existing.PriorityScore {
			priorityInc += basePriority - existing.PriorityScore
		}
		mut := datastore.NewMutation().
			Inc("reportCount", int64(1)).
			Inc("reasonCounts."+report.ReasonCategory, int64(1)).
			Set("updatedAt", now)
		if newlyEscalated {
			priorityInc += escalationPriorityBoost
			mut = mut.Set("escalated", true).Set("escalatedAt", now)
		}
		mut = mut.Inc("priorityScore", priorityInc)

		var updatedCase moderationCaseDoc
		updErr := casesCol.FindOneAndUpdate(
			tx,
			datastore.Eq("caseId", existing.CaseID),
			mut,
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updatedCase,
		)
		if updErr != nil {
			return updErr
		}

		outcome = api.SubmitReportOutcome{
			Report:    toAPIReport(repDoc),
			Case:      toAPICase(updatedCase),
			Escalated: updatedCase.Escalated,
		}
		return nil
	})
	if err != nil {
		return api.SubmitReportOutcome{}, err
	}
	return outcome, nil
}

func (s *ModerationStore) ListMyReports(ctx context.Context, reporterAccountID, status string, page, pageSize int) ([]api.UserReportWithReceipt, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	reportsCol := ds.Collection(colReports)
	casesCol := ds.Collection(colCases)

	filter := datastore.Eq("reporterAccountId", reporterAccountID)
	if status != "" {
		// Find all reports for this reporter and filter by matching case status when status filter is supplied.
		var allReports []userReportDoc
		if err := reportsCol.Find(ctx, filter, datastore.FindOptions{
			Sort: []datastore.SortField{datastore.Desc("createdAt")},
		}, &allReports); err != nil {
			return nil, 0, err
		}
		caseMap, err := s.loadCasesByIDs(ctx, casesCol, allReports)
		if err != nil {
			return nil, 0, err
		}
		matched := make([]api.UserReportWithReceipt, 0, len(allReports))
		for _, rep := range allReports {
			c := caseMap[rep.CaseID]
			if c.Status != status {
				continue
			}
			matched = append(matched, api.UserReportWithReceipt{
				Report:         toAPIReport(rep),
				CaseStatus:     c.Status,
				CaseDecision:   c.Decision,
				ResolutionNote: c.ResolutionNote,
				ResolvedAt:     c.ResolvedAt,
			})
		}
		total := int64(len(matched))
		start := (page - 1) * pageSize
		if start >= len(matched) {
			return []api.UserReportWithReceipt{}, total, nil
		}
		end := min(start+pageSize, len(matched))
		return matched[start:end], total, nil
	}

	total, err := reportsCol.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []userReportDoc
	if err := reportsCol.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	caseMap, err := s.loadCasesByIDs(ctx, casesCol, docs)
	if err != nil {
		return nil, 0, err
	}
	out := make([]api.UserReportWithReceipt, 0, len(docs))
	for _, rep := range docs {
		c := caseMap[rep.CaseID]
		out = append(out, api.UserReportWithReceipt{
			Report:         toAPIReport(rep),
			CaseStatus:     c.Status,
			CaseDecision:   c.Decision,
			ResolutionNote: c.ResolutionNote,
			ResolvedAt:     c.ResolvedAt,
		})
	}
	return out, total, nil
}

func (s *ModerationStore) loadCasesByIDs(ctx context.Context, casesCol datastore.Collection, reports []userReportDoc) (map[string]moderationCaseDoc, error) {
	out := make(map[string]moderationCaseDoc, len(reports))
	if len(reports) == 0 {
		return out, nil
	}
	seen := make(map[string]struct{}, len(reports))
	ids := make([]string, 0, len(reports))
	for _, r := range reports {
		if _, ok := seen[r.CaseID]; !ok {
			seen[r.CaseID] = struct{}{}
			ids = append(ids, r.CaseID)
		}
	}
	var docs []moderationCaseDoc
	if err := casesCol.Find(ctx, datastore.In("caseId", ids), datastore.FindOptions{}, &docs); err != nil {
		return nil, err
	}
	for _, d := range docs {
		out[d.CaseID] = d
	}
	return out, nil
}

func (s *ModerationStore) ListCases(ctx context.Context, q api.CaseQuery) ([]api.ModerationCase, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePage(q.Page, q.PageSize)
	var conds []datastore.Filter
	if q.Status != "" {
		conds = append(conds, datastore.Eq("status", q.Status))
	}
	if q.TargetType != "" {
		conds = append(conds, datastore.Eq("targetType", q.TargetType))
	}
	if q.MinPriority > 0 {
		conds = append(conds, datastore.Gte("priorityScore", q.MinPriority))
	}
	if kw := strings.TrimSpace(q.Query); kw != "" {
		conds = append(conds, datastore.Or(
			datastore.Contains("caseId", kw, true),
			datastore.Contains("targetId", kw, true),
			datastore.Contains("snapshot.title", kw, true),
			datastore.Contains("snapshot.body", kw, true),
		))
	}
	filter := datastore.And(conds...)
	sortFields := []datastore.SortField{datastore.Desc("priorityScore"), datastore.Desc("updatedAt")}
	if q.Sort == "latest" {
		sortFields = []datastore.SortField{datastore.Desc("updatedAt"), datastore.Desc("caseId")}
	}

	col := ds.Collection(colCases)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []moderationCaseDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  sortFields,
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.ModerationCase, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPICase(d))
	}
	return out, total, nil
}

func (s *ModerationStore) GetCase(ctx context.Context, caseID string) (api.ModerationCase, error) {
	ds, err := s.store()
	if err != nil {
		return api.ModerationCase{}, err
	}
	var doc moderationCaseDoc
	err = ds.Collection(colCases).FindOne(ctx, datastore.Eq("caseId", caseID), datastore.FindOneOptions{}, &doc)
	if err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ModerationCase{}, api.ErrNotFound
		}
		return api.ModerationCase{}, err
	}
	return toAPICase(doc), nil
}

func (s *ModerationStore) GetCaseDetail(ctx context.Context, caseID string) (api.CaseDetail, error) {
	ds, err := s.store()
	if err != nil {
		return api.CaseDetail{}, err
	}
	c, err := s.GetCase(ctx, caseID)
	if err != nil {
		return api.CaseDetail{}, err
	}

	var repDocs []userReportDoc
	if err := ds.Collection(colReports).Find(ctx, datastore.Eq("caseId", caseID), datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt")},
		Limit: 200,
	}, &repDocs); err != nil {
		return api.CaseDetail{}, err
	}
	reports := make([]api.UserReport, 0, len(repDocs))
	for _, rd := range repDocs {
		reports = append(reports, toAPIReport(rd))
	}

	var actDocs []moderationActionDoc
	if err := ds.Collection(colActions).Find(ctx, datastore.Eq("caseId", caseID), datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Asc("createdAt")},
		Limit: 200,
	}, &actDocs); err != nil {
		return api.CaseDetail{}, err
	}
	actions := make([]api.ModerationAction, 0, len(actDocs))
	for _, ad := range actDocs {
		actions = append(actions, toAPIAction(ad))
	}

	return api.CaseDetail{
		Case:    c,
		Reports: reports,
		Actions: actions,
	}, nil
}

// ClaimCaseLease atomically acquires or refreshes a reviewer lease lock via FindOneAndUpdate.
func (s *ModerationStore) ClaimCaseLease(ctx context.Context, caseID, reviewerID string, leaseTTLMs, now int64) (api.ModerationCase, error) {
	ds, err := s.store()
	if err != nil {
		return api.ModerationCase{}, err
	}
	now = s.nowMillis(now)
	col := ds.Collection(colCases)
	filter := datastore.And(
		datastore.Eq("caseId", caseID),
		datastore.In("status", []string{api.CaseStatusOpen, api.CaseStatusInReview}),
		datastore.Or(
			datastore.Eq("leasedBy", ""),
			datastore.Eq("leasedBy", reviewerID),
			datastore.Lte("leaseExpiresAt", now),
		),
	)
	mut := datastore.NewMutation().
		Set("status", api.CaseStatusInReview).
		Set("leasedBy", reviewerID).
		Set("leasedAt", now).
		Set("leaseExpiresAt", now+leaseTTLMs).
		Set("updatedAt", now)
	var doc moderationCaseDoc
	err = col.FindOneAndUpdate(ctx, filter, mut, datastore.FindOneAndUpdateOptions{ReturnAfter: true}, &doc)
	if err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			cur, gErr := s.GetCase(ctx, caseID)
			if gErr != nil {
				return api.ModerationCase{}, gErr
			}
			if cur.Status == api.CaseStatusResolved || cur.Status == api.CaseStatusDismissed {
				return api.ModerationCase{}, api.ErrInvalidState
			}
			return api.ModerationCase{}, api.ErrLeaseConflict
		}
		return api.ModerationCase{}, err
	}
	return toAPICase(doc), nil
}

// ReleaseCaseLease atomically releases an active reviewer lease back to open status.
func (s *ModerationStore) ReleaseCaseLease(ctx context.Context, caseID, reviewerID string, now int64) (api.ModerationCase, error) {
	ds, err := s.store()
	if err != nil {
		return api.ModerationCase{}, err
	}
	now = s.nowMillis(now)
	col := ds.Collection(colCases)
	filter := datastore.And(
		datastore.Eq("caseId", caseID),
		datastore.In("status", []string{api.CaseStatusOpen, api.CaseStatusInReview}),
		datastore.Or(
			datastore.Eq("leasedBy", ""),
			datastore.Eq("leasedBy", reviewerID),
			datastore.Lte("leaseExpiresAt", now),
		),
	)
	mut := datastore.NewMutation().
		Set("status", api.CaseStatusOpen).
		Set("leasedBy", "").
		Set("leasedAt", int64(0)).
		Set("leaseExpiresAt", int64(0)).
		Set("updatedAt", now)
	var doc moderationCaseDoc
	err = col.FindOneAndUpdate(ctx, filter, mut, datastore.FindOneAndUpdateOptions{ReturnAfter: true}, &doc)
	if err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			cur, gErr := s.GetCase(ctx, caseID)
			if gErr != nil {
				return api.ModerationCase{}, gErr
			}
			if cur.Status == api.CaseStatusResolved || cur.Status == api.CaseStatusDismissed {
				return api.ModerationCase{}, api.ErrInvalidState
			}
			return api.ModerationCase{}, api.ErrLeaseConflict
		}
		return api.ModerationCase{}, err
	}
	return toAPICase(doc), nil
}

func (s *ModerationStore) ResolveCaseRecord(ctx context.Context, caseID, reviewerID, decision, reason, violationClause string, now int64) (api.ModerationCase, []string, error) {
	ds, err := s.store()
	if err != nil {
		return api.ModerationCase{}, nil, err
	}
	now = s.nowMillis(now)
	nextStatus := api.CaseStatusResolved
	if decision == api.DecisionDismiss {
		nextStatus = api.CaseStatusDismissed
	}
	col := ds.Collection(colCases)
	conds := []datastore.Filter{
		datastore.Eq("caseId", caseID),
		datastore.In("status", []string{api.CaseStatusOpen, api.CaseStatusInReview}),
	}
	if !strings.HasPrefix(reviewerID, "jury:") {
		// Jury settlement overrides any stale reviewer lease on the linked case.
		conds = append(conds, datastore.Or(
			datastore.Eq("leasedBy", ""),
			datastore.Eq("leasedBy", reviewerID),
			datastore.Lte("leaseExpiresAt", now),
		))
	}
	mut := datastore.NewMutation().
		Set("status", nextStatus).
		Set("decision", decision).
		Set("resolutionNote", reason).
		Set("violationClause", violationClause).
		Set("resolvedBy", reviewerID).
		Set("resolvedAt", now).
		Set("leasedBy", "").
		Set("leasedAt", int64(0)).
		Set("leaseExpiresAt", int64(0)).
		Set("updatedAt", now)
	var doc moderationCaseDoc
	err = col.FindOneAndUpdate(ctx, datastore.And(conds...), mut, datastore.FindOneAndUpdateOptions{ReturnAfter: true}, &doc)
	if err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			cur, gErr := s.GetCase(ctx, caseID)
			if gErr != nil {
				return api.ModerationCase{}, nil, gErr
			}
			if cur.Status == api.CaseStatusResolved || cur.Status == api.CaseStatusDismissed {
				return api.ModerationCase{}, nil, api.ErrInvalidState
			}
			return api.ModerationCase{}, nil, api.ErrLeaseConflict
		}
		return api.ModerationCase{}, nil, err
	}

	// Collect all distinct reporter account IDs for resolution notification receipts.
	var reps []userReportDoc
	if err := ds.Collection(colReports).Find(ctx, datastore.Eq("caseId", caseID), datastore.FindOptions{}, &reps); err != nil {
		return toAPICase(doc), nil, nil
	}
	seen := make(map[string]struct{}, len(reps))
	reporterIDs := make([]string, 0, len(reps))
	for _, r := range reps {
		if r.ReporterAccountID == "" {
			continue
		}
		if _, dup := seen[r.ReporterAccountID]; dup {
			continue
		}
		seen[r.ReporterAccountID] = struct{}{}
		reporterIDs = append(reporterIDs, r.ReporterAccountID)
	}
	return toAPICase(doc), reporterIDs, nil
}

func (s *ModerationStore) RecordAction(ctx context.Context, action api.ModerationAction) (api.ModerationAction, error) {
	ds, err := s.store()
	if err != nil {
		return api.ModerationAction{}, err
	}
	now := s.nowMillis(action.CreatedAt)
	id, err := s.newID(now)
	if err != nil {
		return api.ModerationAction{}, err
	}
	doc := moderationActionDoc{
		ActionID:         id,
		CaseID:           action.CaseID,
		TargetType:       action.TargetType,
		TargetID:         action.TargetID,
		SubjectAccountID: action.SubjectAccountID,
		ActorAccountID:   action.ActorAccountID,
		Decision:         action.Decision,
		Reason:           action.Reason,
		ViolationClause:  action.ViolationClause,
		Capability:       action.Capability,
		DurationSeconds:  action.DurationSeconds,
		CreditDelta:      action.CreditDelta,
		CreatedAt:        now,
	}
	if err := ds.Collection(colActions).InsertOne(ctx, doc); err != nil {
		return api.ModerationAction{}, err
	}
	return toAPIAction(doc), nil
}

func (s *ModerationStore) ListUnsampledResolvedCases(ctx context.Context, reviewerAccountID string, limit int) ([]api.ModerationCase, error) {
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	// Gather already-sampled case IDs.
	var sampled []struct {
		CaseID string `store:"caseId"`
	}
	if err := ds.Collection(colQASamples).Find(ctx, datastore.All(), datastore.FindOptions{
		Projection: []string{"caseId"},
	}, &sampled); err != nil {
		return nil, err
	}
	sampledIDs := make([]string, 0, len(sampled))
	for _, sItem := range sampled {
		sampledIDs = append(sampledIDs, sItem.CaseID)
	}

	conds := []datastore.Filter{
		datastore.In("status", []string{api.CaseStatusResolved, api.CaseStatusDismissed}),
	}
	if len(sampledIDs) > 0 {
		conds = append(conds, datastore.Nin("caseId", sampledIDs))
	}
	if reviewerAccountID != "" {
		conds = append(conds, datastore.Eq("resolvedBy", reviewerAccountID))
	}

	var docs []moderationCaseDoc
	if err := ds.Collection(colCases).Find(ctx, datastore.And(conds...), datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("resolvedAt")},
		Limit: int64(limit),
	}, &docs); err != nil {
		return nil, err
	}
	out := make([]api.ModerationCase, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPICase(d))
	}
	return out, nil
}

func (s *ModerationStore) InsertQASamples(ctx context.Context, samples []api.QASample) ([]api.QASample, error) {
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	col := ds.Collection(colQASamples)
	inserted := make([]api.QASample, 0, len(samples))
	for _, sp := range samples {
		now := s.nowMillis(sp.DrawnAt)
		id, idErr := s.newID(now)
		if idErr != nil {
			return inserted, idErr
		}
		doc := qaSampleDoc{
			SampleID:         id,
			CaseID:           sp.CaseID,
			OriginalReviewer: sp.OriginalReviewer,
			OriginalDecision: sp.OriginalDecision,
			TargetType:       sp.TargetType,
			TargetID:         sp.TargetID,
			Status:           api.QAStatusPending,
			DrawnAt:          now,
		}
		if insErr := col.InsertOne(ctx, doc); insErr != nil {
			if errors.Is(insErr, datastore.ErrDuplicateKey) {
				continue
			}
			return inserted, insErr
		}
		inserted = append(inserted, toAPIQASample(doc))
	}
	return inserted, nil
}

func (s *ModerationStore) ListQASamples(ctx context.Context, q api.QASampleQuery) ([]api.QASample, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePage(q.Page, q.PageSize)
	var conds []datastore.Filter
	if q.Status != "" {
		conds = append(conds, datastore.Eq("status", q.Status))
	}
	if q.OriginalReviewer != "" {
		conds = append(conds, datastore.Eq("originalReviewer", q.OriginalReviewer))
	}
	if q.Verdict != "" {
		conds = append(conds, datastore.Eq("verdict", q.Verdict))
	}
	filter := datastore.And(conds...)
	col := ds.Collection(colQASamples)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []qaSampleDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("drawnAt"), datastore.Desc("sampleId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.QASample, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIQASample(d))
	}
	return out, total, nil
}

func (s *ModerationStore) ReviewQASample(ctx context.Context, sampleID, qaReviewerID, verdict, note string, now int64) (api.QASample, error) {
	ds, err := s.store()
	if err != nil {
		return api.QASample{}, err
	}
	now = s.nowMillis(now)
	var doc qaSampleDoc
	err = ds.Collection(colQASamples).FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("sampleId", sampleID),
			datastore.Eq("status", api.QAStatusPending),
		),
		datastore.NewMutation().
			Set("status", api.QAStatusReviewed).
			Set("verdict", verdict).
			Set("qaReviewerId", qaReviewerID).
			Set("note", note).
			Set("reviewedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&doc,
	)
	if err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			var existing qaSampleDoc
			if findErr := ds.Collection(colQASamples).FindOne(ctx, datastore.Eq("sampleId", sampleID), datastore.FindOneOptions{}, &existing); findErr != nil {
				if errors.Is(findErr, datastore.ErrNotFound) {
					return api.QASample{}, api.ErrNotFound
				}
				return api.QASample{}, findErr
			}
			return api.QASample{}, api.ErrInvalidState
		}
		return api.QASample{}, err
	}
	return toAPIQASample(doc), nil
}

func (s *ModerationStore) GetReviewerQAStats(ctx context.Context, reviewerAccountID string) (api.ReviewerQAStats, error) {
	ds, err := s.store()
	if err != nil {
		return api.ReviewerQAStats{}, err
	}
	filter := datastore.All()
	if reviewerAccountID != "" {
		filter = datastore.Eq("originalReviewer", reviewerAccountID)
	}
	var docs []qaSampleDoc
	if err := ds.Collection(colQASamples).Find(ctx, filter, datastore.FindOptions{}, &docs); err != nil {
		return api.ReviewerQAStats{}, err
	}
	stats := api.ReviewerQAStats{
		ReviewerAccountID: reviewerAccountID,
		TotalSamples:      int64(len(docs)),
	}
	for _, d := range docs {
		if d.Status != api.QAStatusReviewed {
			continue
		}
		stats.ReviewedCount++
		switch d.Verdict {
		case api.QAVerdictAccurate:
			stats.AccurateCount++
		case api.QAVerdictOverturned:
			stats.OverturnedCount++
		}
	}
	if stats.ReviewedCount > 0 {
		stats.AccuracyRate = float64(stats.AccurateCount) / float64(stats.ReviewedCount)
	}
	return stats, nil
}
