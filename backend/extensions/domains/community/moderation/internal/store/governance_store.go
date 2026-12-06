package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// --- 4. Fine-Grained Single-Capability Restrictions ---

func (s *ModerationStore) UpsertCapabilityRestriction(ctx context.Context, r api.CapabilityRestriction) (api.CapabilityRestriction, error) {
	db, err := s.database()
	if err != nil {
		return api.CapabilityRestriction{}, err
	}
	now := s.nowMillis(r.IssuedAt)
	id, err := s.newID(now)
	if err != nil {
		return api.CapabilityRestriction{}, err
	}
	var doc capabilityRestrictionDoc
	err = s.primaryCol(db, colCapabilityRestrictions).FindOneAndUpdate(
		ctx,
		bson.M{"accountId": r.AccountID, "capability": r.Capability},
		bson.M{
			"$set": bson.M{
				"restrictionId":   id,
				"uid":             r.UID,
				"reason":          r.Reason,
				"violationClause": r.ViolationClause,
				"issuedBy":        r.IssuedBy,
				"issuedAt":        now,
				"expiresAt":       r.ExpiresAt,
				"penaltyId":       r.PenaltyID,
			},
			"$unset": bson.M{
				"revokedAt": "",
				"revokedBy": "",
			},
			"$setOnInsert": bson.M{
				"accountId":  r.AccountID,
				"capability": r.Capability,
			},
		},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&doc)
	if err != nil {
		return api.CapabilityRestriction{}, err
	}
	if s.capCache != nil {
		s.capCache.Delete(capCacheKey(r.AccountID, r.Capability))
	}
	return toAPICapabilityRestriction(doc), nil
}

func (s *ModerationStore) RevokeCapabilityRestriction(ctx context.Context, accountID, capability, revokedBy string, now int64) (bool, error) {
	db, err := s.database()
	if err != nil {
		return false, err
	}
	now = s.nowMillis(now)
	res, err := s.primaryCol(db, colCapabilityRestrictions).UpdateOne(
		ctx,
		bson.M{
			"accountId":  accountID,
			"capability": capability,
			"revokedAt":  bson.M{"$exists": false},
		},
		bson.M{
			"$set": bson.M{
				"revokedAt": now,
				"revokedBy": revokedBy,
			},
		},
	)
	if err != nil {
		return false, err
	}
	if s.capCache != nil {
		s.capCache.Delete(capCacheKey(accountID, capability))
	}
	return res.ModifiedCount > 0, nil
}

func (s *ModerationStore) GetActiveCapabilityRestriction(ctx context.Context, accountID, capability string, now int64) (api.CapabilityRestriction, bool, error) {
	now = s.nowMillis(now)
	load := func(loadCtx context.Context) (cachedCapability, error) {
		db, err := s.database()
		if err != nil {
			return cachedCapability{}, err
		}
		var doc capabilityRestrictionDoc
		err = s.readCol(db, colCapabilityRestrictions).FindOne(
			loadCtx,
			bson.M{"accountId": accountID, "capability": capability},
		).Decode(&doc)
		if errors.Is(err, mongo.ErrNoDocuments) {
			return cachedCapability{found: false}, nil
		}
		if err != nil {
			return cachedCapability{}, err
		}
		return cachedCapability{
			found:       true,
			restriction: toAPICapabilityRestriction(doc),
		}, nil
	}

	val, err := hotcache.GetOrLoad(ctx, s.capCache, capCacheKey(accountID, capability), load)
	if err != nil {
		return api.CapabilityRestriction{}, false, err
	}
	if !val.found || !val.restriction.IsActiveAt(now) {
		return api.CapabilityRestriction{}, false, nil
	}
	return val.restriction, true, nil
}

func (s *ModerationStore) ListCapabilityRestrictions(ctx context.Context, accountID string, includeExpired bool, now int64) ([]api.CapabilityRestriction, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	now = s.nowMillis(now)
	cur, err := s.readCol(db, colCapabilityRestrictions).Find(
		ctx,
		bson.M{"accountId": accountID},
		options.Find().SetSort(bson.D{{Key: "issuedAt", Value: -1}}),
	)
	if err != nil {
		return nil, err
	}
	defer closeCursor(ctx, cur)
	var docs []capabilityRestrictionDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]api.CapabilityRestriction, 0, len(docs))
	for _, d := range docs {
		r := toAPICapabilityRestriction(d)
		if !includeExpired && !r.IsActiveAt(now) {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

// --- 5. Credit Score, Ledger, Penalty Notices, Appeals & Monthly Transparency ---

func (s *ModerationStore) GetCreditScore(ctx context.Context, accountID string, initialScore int) (api.CreditScore, error) {
	db, err := s.database()
	if err != nil {
		return api.CreditScore{}, err
	}
	var doc creditScoreDoc
	err = s.readCol(db, colCreditScores).FindOne(ctx, bson.M{"accountId": accountID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.CreditScore{
			AccountID: accountID,
			Score:     initialScore,
		}, nil
	}
	if err != nil {
		return api.CreditScore{}, err
	}
	return toAPICreditScore(doc), nil
}

func (s *ModerationStore) ApplyCreditDelta(
	ctx context.Context,
	accountID string,
	uid int64,
	delta, initialScore, minScore, maxScore int,
	reason, refType, refID, actorID string,
	markPenalty, markRecovery bool,
	now int64,
) (api.CreditScore, api.CreditLedgerEntry, error) {
	db, err := s.database()
	if err != nil {
		return api.CreditScore{}, api.CreditLedgerEntry{}, err
	}
	now = s.nowMillis(now)
	ledgerID, err := s.newID(now)
	if err != nil {
		return api.CreditScore{}, api.CreditLedgerEntry{}, err
	}

	var savedScore api.CreditScore
	var savedLedger api.CreditLedgerEntry

	err = s.withTx(ctx, func(tx context.Context) error {
		scoresCol := s.primaryCol(db, colCreditScores)
		ledgerCol := s.primaryCol(db, colCreditScoreLedger)

		var doc creditScoreDoc
		findErr := scoresCol.FindOne(tx, bson.M{"accountId": accountID}).Decode(&doc)
		if errors.Is(findErr, mongo.ErrNoDocuments) {
			doc = creditScoreDoc{
				AccountID: accountID,
				UID:       uid,
				Score:     initialScore,
			}
		} else if findErr != nil {
			return findErr
		}
		if doc.UID == 0 && uid > 0 {
			doc.UID = uid
		}

		nextScore := doc.Score + delta
		if nextScore < minScore {
			nextScore = minScore
		}
		if nextScore > maxScore {
			nextScore = maxScore
		}
		effectiveDelta := nextScore - doc.Score
		doc.Score = nextScore
		if markPenalty {
			doc.LastPenaltyAt = now
		}
		if markRecovery {
			doc.LastRecoveryAt = now
		}
		doc.UpdatedAt = now

		if _, upErr := scoresCol.UpdateOne(
			tx,
			bson.M{"accountId": accountID},
			bson.M{"$set": doc},
			options.UpdateOne().SetUpsert(true),
		); upErr != nil {
			return upErr
		}

		ledDoc := creditLedgerDoc{
			LedgerID:       ledgerID,
			AccountID:      accountID,
			UID:            doc.UID,
			Delta:          effectiveDelta,
			BalanceAfter:   nextScore,
			Reason:         reason,
			RefType:        refType,
			RefID:          refID,
			ActorAccountID: actorID,
			CreatedAt:      now,
		}
		if _, insErr := ledgerCol.InsertOne(tx, ledDoc); insErr != nil {
			return insErr
		}
		savedScore = toAPICreditScore(doc)
		savedLedger = toAPICreditLedger(ledDoc)
		return nil
	})
	if err != nil {
		return api.CreditScore{}, api.CreditLedgerEntry{}, err
	}
	return savedScore, savedLedger, nil
}

func (s *ModerationStore) ListCreditLedger(ctx context.Context, accountID string, page, pageSize int) ([]api.CreditLedgerEntry, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	col := s.readCol(db, colCreditScoreLedger)
	filter := bson.M{"accountId": accountID}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	cur, err := col.Find(
		ctx,
		filter,
		options.Find().
			SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "ledgerId", Value: -1}}).
			SetSkip(int64((page - 1) * pageSize)).
			SetLimit(int64(pageSize)),
	)
	if err != nil {
		return nil, 0, err
	}
	defer closeCursor(ctx, cur)
	var docs []creditLedgerDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.CreditLedgerEntry, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPICreditLedger(d))
	}
	return out, total, nil
}

func (s *ModerationStore) CreatePenaltyNotice(ctx context.Context, p api.PenaltyNotice) (api.PenaltyNotice, error) {
	db, err := s.database()
	if err != nil {
		return api.PenaltyNotice{}, err
	}
	now := s.nowMillis(p.CreatedAt)
	id, err := s.newID(now)
	if err != nil {
		return api.PenaltyNotice{}, err
	}
	doc := penaltyNoticeDoc{
		PenaltyID:            id,
		AccountID:            p.AccountID,
		UID:                  p.UID,
		CaseID:               p.CaseID,
		TargetType:           p.TargetType,
		TargetID:             p.TargetID,
		ViolationClause:      p.ViolationClause,
		Reason:               p.Reason,
		Capability:           p.Capability,
		RestrictionID:        p.RestrictionID,
		RestrictionExpiresAt: p.RestrictionExpiresAt,
		CreditDelta:          p.CreditDelta,
		AppealDeadline:       p.AppealDeadline,
		Status:               p.Status,
		IssuedBy:             p.IssuedBy,
		CreatedAt:            now,
		UpdatedAt:            now,
	}
	if _, err := s.primaryCol(db, colPenaltyNotices).InsertOne(ctx, doc); err != nil {
		return api.PenaltyNotice{}, err
	}
	return toAPIPenaltyNotice(doc), nil
}

func (s *ModerationStore) GetPenaltyNotice(ctx context.Context, penaltyID string) (api.PenaltyNotice, error) {
	db, err := s.database()
	if err != nil {
		return api.PenaltyNotice{}, err
	}
	var doc penaltyNoticeDoc
	err = s.primaryCol(db, colPenaltyNotices).FindOne(ctx, bson.M{"penaltyId": penaltyID}).Decode(&doc)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.PenaltyNotice{}, api.ErrNotFound
		}
		return api.PenaltyNotice{}, err
	}
	return toAPIPenaltyNotice(doc), nil
}

func (s *ModerationStore) ListPenaltyNotices(ctx context.Context, accountID string, page, pageSize int) ([]api.PenaltyNotice, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	col := s.readCol(db, colPenaltyNotices)
	filter := bson.M{"accountId": accountID}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	cur, err := col.Find(
		ctx,
		filter,
		options.Find().
			SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "penaltyId", Value: -1}}).
			SetSkip(int64((page - 1) * pageSize)).
			SetLimit(int64(pageSize)),
	)
	if err != nil {
		return nil, 0, err
	}
	defer closeCursor(ctx, cur)
	var docs []penaltyNoticeDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.PenaltyNotice, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIPenaltyNotice(d))
	}
	return out, total, nil
}

func (s *ModerationStore) UpdatePenaltyStatus(ctx context.Context, penaltyID, status string, now int64) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	now = s.nowMillis(now)
	_, err = s.primaryCol(db, colPenaltyNotices).UpdateOne(
		ctx,
		bson.M{"penaltyId": penaltyID},
		bson.M{"$set": bson.M{"status": status, "updatedAt": now}},
	)
	return err
}

func (s *ModerationStore) CountActivePenalties(ctx context.Context, accountID string, now int64) (int, error) {
	db, err := s.database()
	if err != nil {
		return 0, err
	}
	now = s.nowMillis(now)
	count, err := s.readCol(db, colPenaltyNotices).CountDocuments(ctx, bson.M{
		"accountId": accountID,
		"status":    api.PenaltyStatusActive,
		"$or": []bson.M{
			{"restrictionExpiresAt": bson.M{"$exists": false}},
			{"restrictionExpiresAt": nil},
			{"restrictionExpiresAt": bson.M{"$gt": now}},
		},
	})
	if err != nil {
		return 0, err
	}
	return int(count), nil
}

func (s *ModerationStore) CreateAppeal(ctx context.Context, a api.ModerationAppeal) (api.ModerationAppeal, error) {
	db, err := s.database()
	if err != nil {
		return api.ModerationAppeal{}, err
	}
	now := s.nowMillis(a.CreatedAt)
	id, err := s.newID(now)
	if err != nil {
		return api.ModerationAppeal{}, err
	}
	doc := moderationAppealDoc{
		AppealID:          id,
		PenaltyID:         a.PenaltyID,
		AccountID:         a.AccountID,
		UID:               a.UID,
		Statement:         a.Statement,
		EvidenceAssetKeys: a.EvidenceAssetKeys,
		Status:            api.AppealStatusPending,
		CreatedAt:         now,
	}
	if _, err := s.primaryCol(db, colAppeals).InsertOne(ctx, doc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return api.ModerationAppeal{}, api.ErrDuplicateAppeal
		}
		return api.ModerationAppeal{}, err
	}
	return toAPIAppeal(doc), nil
}

func (s *ModerationStore) GetAppeal(ctx context.Context, appealID string) (api.ModerationAppeal, error) {
	db, err := s.database()
	if err != nil {
		return api.ModerationAppeal{}, err
	}
	var doc moderationAppealDoc
	err = s.primaryCol(db, colAppeals).FindOne(ctx, bson.M{"appealId": appealID}).Decode(&doc)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.ModerationAppeal{}, api.ErrNotFound
		}
		return api.ModerationAppeal{}, err
	}
	return toAPIAppeal(doc), nil
}

func (s *ModerationStore) ListMyAppeals(ctx context.Context, accountID string, page, pageSize int) ([]api.ModerationAppeal, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	col := s.readCol(db, colAppeals)
	filter := bson.M{"accountId": accountID}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	cur, err := col.Find(
		ctx,
		filter,
		options.Find().
			SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "appealId", Value: -1}}).
			SetSkip(int64((page - 1) * pageSize)).
			SetLimit(int64(pageSize)),
	)
	if err != nil {
		return nil, 0, err
	}
	defer closeCursor(ctx, cur)
	var docs []moderationAppealDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.ModerationAppeal, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIAppeal(d))
	}
	return out, total, nil
}

func (s *ModerationStore) ListAdminAppeals(ctx context.Context, status string, page, pageSize int) ([]api.ModerationAppeal, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	col := s.readCol(db, colAppeals)
	filter := bson.M{}
	if status != "" {
		filter["status"] = status
	}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	cur, err := col.Find(
		ctx,
		filter,
		options.Find().
			SetSort(bson.D{{Key: "createdAt", Value: 1}, {Key: "appealId", Value: 1}}).
			SetSkip(int64((page - 1) * pageSize)).
			SetLimit(int64(pageSize)),
	)
	if err != nil {
		return nil, 0, err
	}
	defer closeCursor(ctx, cur)
	var docs []moderationAppealDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.ModerationAppeal, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIAppeal(d))
	}
	return out, total, nil
}

func (s *ModerationStore) ResolveAppealRecord(ctx context.Context, appealID, reviewerID, status, note string, now int64) (api.ModerationAppeal, error) {
	db, err := s.database()
	if err != nil {
		return api.ModerationAppeal{}, err
	}
	now = s.nowMillis(now)
	var doc moderationAppealDoc
	err = s.primaryCol(db, colAppeals).FindOneAndUpdate(
		ctx,
		bson.M{"appealId": appealID, "status": api.AppealStatusPending},
		bson.M{
			"$set": bson.M{
				"status":         status,
				"reviewerId":     reviewerID,
				"resolutionNote": note,
				"reviewedAt":     now,
			},
		},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&doc)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			if _, gErr := s.GetAppeal(ctx, appealID); gErr != nil {
				return api.ModerationAppeal{}, gErr
			}
			return api.ModerationAppeal{}, api.ErrInvalidState
		}
		return api.ModerationAppeal{}, err
	}
	return toAPIAppeal(doc), nil
}

// AggregateMonthlyTransparency returns strictly non-PII aggregated monthly governance statistics.
func (s *ModerationStore) AggregateMonthlyTransparency(ctx context.Context, month string, startMs, endMs int64) (api.MonthlyTransparencyReport, error) {
	db, err := s.database()
	if err != nil {
		return api.MonthlyTransparencyReport{}, err
	}
	report := api.MonthlyTransparencyReport{
		Month:                              month,
		ResolvedByCategory:                 map[string]int64{},
		ResolvedByDecision:                 map[string]int64{},
		CapabilityRestrictionsByCapability: map[string]int64{},
	}
	timeRange := bson.M{"$gte": startMs, "$lt": endMs}

	// 1. Total user reports filed in month.
	report.TotalReports, err = s.readCol(db, colReports).CountDocuments(ctx, bson.M{"createdAt": timeRange})
	if err != nil {
		return api.MonthlyTransparencyReport{}, err
	}

	// 2. Resolved/dismissed cases breakdown by category and decision.
	caseCur, err := s.readCol(db, colCases).Find(ctx, bson.M{
		"status":     bson.M{"$in": []string{api.CaseStatusResolved, api.CaseStatusDismissed}},
		"resolvedAt": timeRange,
	})
	if err != nil {
		return api.MonthlyTransparencyReport{}, err
	}
	defer closeCursor(ctx, caseCur)
	var cases []moderationCaseDoc
	if err := caseCur.All(ctx, &cases); err != nil {
		return api.MonthlyTransparencyReport{}, err
	}
	for _, c := range cases {
		if c.Status == api.CaseStatusDismissed {
			report.DismissedCases++
		} else {
			report.ResolvedCases++
		}
		if c.Decision != "" {
			report.ResolvedByDecision[c.Decision]++
		}
		for cat, cnt := range c.ReasonCounts {
			if cnt > 0 {
				report.ResolvedByCategory[cat] += cnt
			}
		}
	}

	// 3. Capability restrictions issued in month.
	restrCur, err := s.readCol(db, colCapabilityRestrictions).Find(ctx, bson.M{"issuedAt": timeRange})
	if err != nil {
		return api.MonthlyTransparencyReport{}, err
	}
	defer closeCursor(ctx, restrCur)
	var restrs []capabilityRestrictionDoc
	if err := restrCur.All(ctx, &restrs); err != nil {
		return api.MonthlyTransparencyReport{}, err
	}
	for _, r := range restrs {
		report.CapabilityRestrictionsIssued++
		report.CapabilityRestrictionsByCapability[r.Capability]++
	}

	// 4. Discipline Jury cases settled in month.
	juryCur, err := s.readCol(db, colJuryCases).Find(ctx, bson.M{
		"status":    api.JuryCaseSettled,
		"settledAt": timeRange,
	})
	if err != nil {
		return api.MonthlyTransparencyReport{}, err
	}
	defer closeCursor(ctx, juryCur)
	var juryCases []juryCaseDoc
	if err := juryCur.All(ctx, &juryCases); err != nil {
		return api.MonthlyTransparencyReport{}, err
	}
	for _, jc := range juryCases {
		report.JuryCasesSettled++
		switch jc.FinalVerdict {
		case api.JuryVerdictViolation:
			report.JuryViolationCount++
		case api.JuryVerdictNoViolation:
			report.JuryNoViolationCount++
		}
	}

	// 5. Appeals reviewed & overturn rate in month.
	appCur, err := s.readCol(db, colAppeals).Find(ctx, bson.M{
		"status":     bson.M{"$in": []string{api.AppealStatusApproved, api.AppealStatusRejected}},
		"reviewedAt": timeRange,
	})
	if err != nil {
		return api.MonthlyTransparencyReport{}, err
	}
	defer closeCursor(ctx, appCur)
	var appeals []moderationAppealDoc
	if err := appCur.All(ctx, &appeals); err != nil {
		return api.MonthlyTransparencyReport{}, err
	}
	for _, a := range appeals {
		report.AppealsReviewed++
		if a.Status == api.AppealStatusApproved {
			report.AppealsApproved++
		}
	}
	if report.AppealsReviewed > 0 {
		report.AppealOverturnRate = float64(report.AppealsApproved) / float64(report.AppealsReviewed)
	}

	// 6. Community Notes published in month.
	report.CommunityNotesPublished, err = s.readCol(db, colCommunityNotes).CountDocuments(ctx, bson.M{
		"status":      api.NoteStatusHelpful,
		"publishedAt": timeRange,
	})
	if err != nil {
		return api.MonthlyTransparencyReport{}, err
	}

	return report, nil
}
