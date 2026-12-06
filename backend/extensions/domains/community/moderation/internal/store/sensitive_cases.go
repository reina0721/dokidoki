package store

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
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
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePage(q.Page, q.PageSize)
	filter := bson.M{}
	if q.Tier != "" {
		filter["tier"] = q.Tier
	}
	if q.Category != "" {
		filter["category"] = q.Category
	}
	if q.Enabled != nil {
		filter["enabled"] = *q.Enabled
	}
	if q.Keyword != "" {
		filter["wordKey"] = bson.M{"$regex": regexp.QuoteMeta(strings.ToLower(q.Keyword))}
	}
	col := s.readCol(db, colSensitiveWords)
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	opts := options.Find().
		SetSort(bson.D{{Key: "updatedAt", Value: -1}, {Key: "wordId", Value: -1}}).
		SetSkip(int64((page - 1) * pageSize)).
		SetLimit(int64(pageSize))
	cur, err := col.Find(ctx, filter, opts)
	if err != nil {
		return nil, 0, err
	}
	defer closeCursor(ctx, cur)

	var docs []sensitiveWordDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.SensitiveWord, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPISensitiveWord(d))
	}
	return out, total, nil
}

func (s *ModerationStore) ListAllEnabledSensitiveWords(ctx context.Context) ([]api.SensitiveWord, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	cur, err := s.primaryCol(db, colSensitiveWords).Find(ctx, bson.M{"enabled": true})
	if err != nil {
		return nil, err
	}
	defer closeCursor(ctx, cur)

	var docs []sensitiveWordDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]api.SensitiveWord, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPISensitiveWord(d))
	}
	return out, nil
}

func (s *ModerationStore) CreateSensitiveWord(ctx context.Context, in api.SensitiveWordInput) (api.SensitiveWord, error) {
	db, err := s.database()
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
	if _, err := s.primaryCol(db, colSensitiveWords).InsertOne(ctx, doc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return api.SensitiveWord{}, api.ErrDuplicateWord
		}
		return api.SensitiveWord{}, err
	}
	return toAPISensitiveWord(doc), nil
}

func (s *ModerationStore) BulkUpsertSensitiveWords(ctx context.Context, items []api.SensitiveWordInput) (int, int, error) {
	db, err := s.database()
	if err != nil {
		return 0, 0, err
	}
	col := s.primaryCol(db, colSensitiveWords)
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
			bson.M{"wordKey": wk},
			bson.M{
				"$set": bson.M{
					"word":        strings.TrimSpace(it.Word),
					"tier":        it.Tier,
					"category":    it.Category,
					"replacement": it.Replacement,
					"enabled":     enabled,
					"updatedBy":   it.ActorID,
					"updatedAt":   now,
				},
				"$setOnInsert": bson.M{
					"wordId":    id,
					"wordKey":   wk,
					"createdBy": it.ActorID,
					"createdAt": now,
				},
			},
			options.UpdateOne().SetUpsert(true),
		)
		if err != nil {
			return created, updated, err
		}
		if res.UpsertedCount > 0 {
			created++
		} else {
			updated++
		}
	}
	return created, updated, nil
}

func (s *ModerationStore) UpdateSensitiveWord(ctx context.Context, wordID string, patch api.SensitiveWordPatch) (api.SensitiveWord, error) {
	db, err := s.database()
	if err != nil {
		return api.SensitiveWord{}, err
	}
	now := s.nowMillis(patch.Now)
	set := bson.M{
		"updatedBy": patch.ActorID,
		"updatedAt": now,
	}
	if patch.Word != nil {
		set["word"] = *patch.Word
		set["wordKey"] = wordKeyOf(*patch.Word)
	}
	if patch.Tier != nil {
		set["tier"] = *patch.Tier
	}
	if patch.Category != nil {
		set["category"] = *patch.Category
	}
	if patch.Replacement != nil {
		set["replacement"] = *patch.Replacement
	}
	if patch.Enabled != nil {
		set["enabled"] = *patch.Enabled
	}
	var doc sensitiveWordDoc
	err = s.primaryCol(db, colSensitiveWords).FindOneAndUpdate(
		ctx,
		bson.M{"wordId": wordID},
		bson.M{"$set": set},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&doc)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.SensitiveWord{}, api.ErrNotFound
		}
		if mongo.IsDuplicateKeyError(err) {
			return api.SensitiveWord{}, api.ErrDuplicateWord
		}
		return api.SensitiveWord{}, err
	}
	return toAPISensitiveWord(doc), nil
}

func (s *ModerationStore) DeleteSensitiveWord(ctx context.Context, wordID string) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	res, err := s.primaryCol(db, colSensitiveWords).DeleteOne(ctx, bson.M{"wordId": wordID})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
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
	db, err := s.database()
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
		casesCol := s.primaryCol(db, colCases)
		reportsCol := s.primaryCol(db, colReports)

		var existing moderationCaseDoc
		findErr := casesCol.FindOne(tx, bson.M{
			"targetType": report.TargetType,
			"targetId":   report.TargetID,
			"status":     bson.M{"$in": []string{api.CaseStatusOpen, api.CaseStatusInReview}},
		}).Decode(&existing)

		if errors.Is(findErr, mongo.ErrNoDocuments) {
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
			if _, insErr := casesCol.InsertOne(tx, newCase); insErr != nil {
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
			if _, insErr := reportsCol.InsertOne(tx, repDoc); insErr != nil {
				if mongo.IsDuplicateKeyError(insErr) {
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
		if _, insErr := reportsCol.InsertOne(tx, repDoc); insErr != nil {
			if mongo.IsDuplicateKeyError(insErr) {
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
		setFields := bson.M{"updatedAt": now}
		if newlyEscalated {
			priorityInc += escalationPriorityBoost
			setFields["escalated"] = true
			setFields["escalatedAt"] = now
		}

		var updatedCase moderationCaseDoc
		updErr := casesCol.FindOneAndUpdate(
			tx,
			bson.M{"caseId": existing.CaseID},
			bson.M{
				"$inc": bson.M{
					"reportCount":                      1,
					"priorityScore":                    priorityInc,
					"reasonCounts." + report.ReasonCategory: 1,
				},
				"$set": setFields,
			},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&updatedCase)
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
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	reportsCol := s.readCol(db, colReports)
	casesCol := s.readCol(db, colCases)

	filter := bson.M{"reporterAccountId": reporterAccountID}
	if status != "" {
		// Find all reports for this reporter and filter by matching case status when status filter is supplied.
		curAll, err := reportsCol.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}))
		if err != nil {
			return nil, 0, err
		}
		defer closeCursor(ctx, curAll)
		var allReports []userReportDoc
		if err := curAll.All(ctx, &allReports); err != nil {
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

	total, err := reportsCol.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	cur, err := reportsCol.Find(
		ctx,
		filter,
		options.Find().
			SetSort(bson.D{{Key: "createdAt", Value: -1}}).
			SetSkip(int64((page - 1) * pageSize)).
			SetLimit(int64(pageSize)),
	)
	if err != nil {
		return nil, 0, err
	}
	defer closeCursor(ctx, cur)

	var docs []userReportDoc
	if err := cur.All(ctx, &docs); err != nil {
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

func (s *ModerationStore) loadCasesByIDs(ctx context.Context, casesCol *mongo.Collection, reports []userReportDoc) (map[string]moderationCaseDoc, error) {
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
	cur, err := casesCol.Find(ctx, bson.M{"caseId": bson.M{"$in": ids}})
	if err != nil {
		return nil, err
	}
	defer closeCursor(ctx, cur)
	var docs []moderationCaseDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	for _, d := range docs {
		out[d.CaseID] = d
	}
	return out, nil
}

func (s *ModerationStore) ListCases(ctx context.Context, q api.CaseQuery) ([]api.ModerationCase, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePage(q.Page, q.PageSize)
	filter := bson.M{}
	if q.Status != "" {
		filter["status"] = q.Status
	}
	if q.TargetType != "" {
		filter["targetType"] = q.TargetType
	}
	if q.MinPriority > 0 {
		filter["priorityScore"] = bson.M{"$gte": q.MinPriority}
	}
	sortDoc := bson.D{{Key: "priorityScore", Value: -1}, {Key: "updatedAt", Value: -1}}
	if q.Sort == "latest" {
		sortDoc = bson.D{{Key: "updatedAt", Value: -1}, {Key: "caseId", Value: -1}}
	}

	col := s.readCol(db, colCases)
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	cur, err := col.Find(
		ctx,
		filter,
		options.Find().SetSort(sortDoc).SetSkip(int64((page - 1) * pageSize)).SetLimit(int64(pageSize)),
	)
	if err != nil {
		return nil, 0, err
	}
	defer closeCursor(ctx, cur)

	var docs []moderationCaseDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.ModerationCase, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPICase(d))
	}
	return out, total, nil
}

func (s *ModerationStore) GetCase(ctx context.Context, caseID string) (api.ModerationCase, error) {
	db, err := s.database()
	if err != nil {
		return api.ModerationCase{}, err
	}
	var doc moderationCaseDoc
	err = s.primaryCol(db, colCases).FindOne(ctx, bson.M{"caseId": caseID}).Decode(&doc)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.ModerationCase{}, api.ErrNotFound
		}
		return api.ModerationCase{}, err
	}
	return toAPICase(doc), nil
}

func (s *ModerationStore) GetCaseDetail(ctx context.Context, caseID string) (api.CaseDetail, error) {
	db, err := s.database()
	if err != nil {
		return api.CaseDetail{}, err
	}
	c, err := s.GetCase(ctx, caseID)
	if err != nil {
		return api.CaseDetail{}, err
	}

	repCur, err := s.readCol(db, colReports).Find(
		ctx,
		bson.M{"caseId": caseID},
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}).SetLimit(200),
	)
	if err != nil {
		return api.CaseDetail{}, err
	}
	defer closeCursor(ctx, repCur)
	var repDocs []userReportDoc
	if err := repCur.All(ctx, &repDocs); err != nil {
		return api.CaseDetail{}, err
	}
	reports := make([]api.UserReport, 0, len(repDocs))
	for _, rd := range repDocs {
		reports = append(reports, toAPIReport(rd))
	}

	actCur, err := s.readCol(db, colActions).Find(
		ctx,
		bson.M{"caseId": caseID},
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: 1}}).SetLimit(200),
	)
	if err != nil {
		return api.CaseDetail{}, err
	}
	defer closeCursor(ctx, actCur)
	var actDocs []moderationActionDoc
	if err := actCur.All(ctx, &actDocs); err != nil {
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
	db, err := s.database()
	if err != nil {
		return api.ModerationCase{}, err
	}
	now = s.nowMillis(now)
	col := s.primaryCol(db, colCases)
	filter := bson.M{
		"caseId": caseID,
		"status": bson.M{"$in": []string{api.CaseStatusOpen, api.CaseStatusInReview}},
		"$or": []bson.M{
			{"leasedBy": ""},
			{"leasedBy": reviewerID},
			{"leaseExpiresAt": bson.M{"$lte": now}},
		},
	}
	update := bson.M{
		"$set": bson.M{
			"status":         api.CaseStatusInReview,
			"leasedBy":       reviewerID,
			"leasedAt":       now,
			"leaseExpiresAt": now + leaseTTLMs,
			"updatedAt":      now,
		},
	}
	var doc moderationCaseDoc
	err = col.FindOneAndUpdate(
		ctx,
		filter,
		update,
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&doc)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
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
	db, err := s.database()
	if err != nil {
		return api.ModerationCase{}, err
	}
	now = s.nowMillis(now)
	col := s.primaryCol(db, colCases)
	filter := bson.M{
		"caseId": caseID,
		"status": bson.M{"$in": []string{api.CaseStatusOpen, api.CaseStatusInReview}},
		"$or": []bson.M{
			{"leasedBy": ""},
			{"leasedBy": reviewerID},
			{"leaseExpiresAt": bson.M{"$lte": now}},
		},
	}
	update := bson.M{
		"$set": bson.M{
			"status":         api.CaseStatusOpen,
			"leasedBy":       "",
			"leasedAt":       int64(0),
			"leaseExpiresAt": int64(0),
			"updatedAt":      now,
		},
	}
	var doc moderationCaseDoc
	err = col.FindOneAndUpdate(
		ctx,
		filter,
		update,
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&doc)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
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
	db, err := s.database()
	if err != nil {
		return api.ModerationCase{}, nil, err
	}
	now = s.nowMillis(now)
	nextStatus := api.CaseStatusResolved
	if decision == api.DecisionDismiss {
		nextStatus = api.CaseStatusDismissed
	}
	col := s.primaryCol(db, colCases)
	filter := bson.M{
		"caseId": caseID,
		"status": bson.M{"$in": []string{api.CaseStatusOpen, api.CaseStatusInReview}},
		"$or": []bson.M{
			{"leasedBy": ""},
			{"leasedBy": reviewerID},
			{"leaseExpiresAt": bson.M{"$lte": now}},
		},
	}
	if strings.HasPrefix(reviewerID, "jury:") {
		// Jury settlement overrides any stale reviewer lease on the linked case.
		delete(filter, "$or")
	}
	update := bson.M{
		"$set": bson.M{
			"status":          nextStatus,
			"decision":        decision,
			"resolutionNote":  reason,
			"violationClause": violationClause,
			"resolvedBy":      reviewerID,
			"resolvedAt":      now,
			"leasedBy":        "",
			"leasedAt":        int64(0),
			"leaseExpiresAt":  int64(0),
			"updatedAt":       now,
		},
	}
	var doc moderationCaseDoc
	err = col.FindOneAndUpdate(
		ctx,
		filter,
		update,
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&doc)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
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
	cur, err := s.readCol(db, colReports).Find(ctx, bson.M{"caseId": caseID})
	if err != nil {
		return toAPICase(doc), nil, nil
	}
	defer closeCursor(ctx, cur)
	var reps []userReportDoc
	if err := cur.All(ctx, &reps); err != nil {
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
	db, err := s.database()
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
	if _, err := s.primaryCol(db, colActions).InsertOne(ctx, doc); err != nil {
		return api.ModerationAction{}, err
	}
	return toAPIAction(doc), nil
}

func (s *ModerationStore) ListUnsampledResolvedCases(ctx context.Context, reviewerAccountID string, limit int) ([]api.ModerationCase, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	// Gather already-sampled case IDs.
	qaCur, err := s.readCol(db, colQASamples).Find(ctx, bson.M{}, options.Find().SetProjection(bson.M{"caseId": 1}))
	if err != nil {
		return nil, err
	}
	defer closeCursor(ctx, qaCur)
	var sampled []struct {
		CaseID string `bson:"caseId"`
	}
	if err := qaCur.All(ctx, &sampled); err != nil {
		return nil, err
	}
	sampledIDs := make([]string, 0, len(sampled))
	for _, sItem := range sampled {
		sampledIDs = append(sampledIDs, sItem.CaseID)
	}

	filter := bson.M{
		"status": bson.M{"$in": []string{api.CaseStatusResolved, api.CaseStatusDismissed}},
	}
	if len(sampledIDs) > 0 {
		filter["caseId"] = bson.M{"$nin": sampledIDs}
	}
	if reviewerAccountID != "" {
		filter["resolvedBy"] = reviewerAccountID
	}

	cur, err := s.readCol(db, colCases).Find(
		ctx,
		filter,
		options.Find().SetSort(bson.D{{Key: "resolvedAt", Value: -1}}).SetLimit(int64(limit)),
	)
	if err != nil {
		return nil, err
	}
	defer closeCursor(ctx, cur)
	var docs []moderationCaseDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]api.ModerationCase, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPICase(d))
	}
	return out, nil
}

func (s *ModerationStore) InsertQASamples(ctx context.Context, samples []api.QASample) ([]api.QASample, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	col := s.primaryCol(db, colQASamples)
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
		if _, insErr := col.InsertOne(ctx, doc); insErr != nil {
			if mongo.IsDuplicateKeyError(insErr) {
				continue
			}
			return inserted, insErr
		}
		inserted = append(inserted, toAPIQASample(doc))
	}
	return inserted, nil
}

func (s *ModerationStore) ListQASamples(ctx context.Context, q api.QASampleQuery) ([]api.QASample, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePage(q.Page, q.PageSize)
	filter := bson.M{}
	if q.Status != "" {
		filter["status"] = q.Status
	}
	if q.OriginalReviewer != "" {
		filter["originalReviewer"] = q.OriginalReviewer
	}
	if q.Verdict != "" {
		filter["verdict"] = q.Verdict
	}
	col := s.readCol(db, colQASamples)
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	cur, err := col.Find(
		ctx,
		filter,
		options.Find().
			SetSort(bson.D{{Key: "drawnAt", Value: -1}, {Key: "sampleId", Value: -1}}).
			SetSkip(int64((page - 1) * pageSize)).
			SetLimit(int64(pageSize)),
	)
	if err != nil {
		return nil, 0, err
	}
	defer closeCursor(ctx, cur)
	var docs []qaSampleDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.QASample, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIQASample(d))
	}
	return out, total, nil
}

func (s *ModerationStore) ReviewQASample(ctx context.Context, sampleID, qaReviewerID, verdict, note string, now int64) (api.QASample, error) {
	db, err := s.database()
	if err != nil {
		return api.QASample{}, err
	}
	now = s.nowMillis(now)
	var doc qaSampleDoc
	err = s.primaryCol(db, colQASamples).FindOneAndUpdate(
		ctx,
		bson.M{"sampleId": sampleID, "status": api.QAStatusPending},
		bson.M{
			"$set": bson.M{
				"status":       api.QAStatusReviewed,
				"verdict":      verdict,
				"qaReviewerId": qaReviewerID,
				"note":         note,
				"reviewedAt":   now,
			},
		},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&doc)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			var existing qaSampleDoc
			if findErr := s.primaryCol(db, colQASamples).FindOne(ctx, bson.M{"sampleId": sampleID}).Decode(&existing); findErr != nil {
				if errors.Is(findErr, mongo.ErrNoDocuments) {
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
	db, err := s.database()
	if err != nil {
		return api.ReviewerQAStats{}, err
	}
	filter := bson.M{}
	if reviewerAccountID != "" {
		filter["originalReviewer"] = reviewerAccountID
	}
	cur, err := s.readCol(db, colQASamples).Find(ctx, filter)
	if err != nil {
		return api.ReviewerQAStats{}, err
	}
	defer closeCursor(ctx, cur)
	var docs []qaSampleDoc
	if err := cur.All(ctx, &docs); err != nil {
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
