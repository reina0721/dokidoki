package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
)

// --- 4. Fine-Grained Single-Capability Restrictions ---

func (s *ModerationStore) UpsertCapabilityRestriction(ctx context.Context, r api.CapabilityRestriction) (api.CapabilityRestriction, error) {
	ds, err := s.store()
	if err != nil {
		return api.CapabilityRestriction{}, err
	}
	now := s.nowMillis(r.IssuedAt)
	id, err := s.newID(now)
	if err != nil {
		return api.CapabilityRestriction{}, err
	}
	var doc capabilityRestrictionDoc
	err = ds.Collection(colCapabilityRestrictions).FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("accountId", r.AccountID),
			datastore.Eq("capability", r.Capability),
		),
		datastore.NewMutation().
			Set("restrictionId", id).
			Set("uid", r.UID).
			Set("reason", r.Reason).
			Set("violationClause", r.ViolationClause).
			Set("issuedBy", r.IssuedBy).
			Set("issuedAt", now).
			Set("expiresAt", r.ExpiresAt).
			Set("penaltyId", r.PenaltyID).
			Unset("revokedAt", "revokedBy").
			SetOnInsert("accountId", r.AccountID).
			SetOnInsert("capability", r.Capability),
		datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
		&doc,
	)
	if err != nil {
		return api.CapabilityRestriction{}, err
	}
	if s.capCache != nil {
		s.capCache.Delete(capCacheKey(r.AccountID, r.Capability))
	}
	return toAPICapabilityRestriction(doc), nil
}

func (s *ModerationStore) RevokeCapabilityRestriction(ctx context.Context, accountID, capability, revokedBy string, now int64) (bool, error) {
	ds, err := s.store()
	if err != nil {
		return false, err
	}
	now = s.nowMillis(now)
	res, err := ds.Collection(colCapabilityRestrictions).UpdateOne(
		ctx,
		datastore.And(
			datastore.Eq("accountId", accountID),
			datastore.Eq("capability", capability),
			datastore.Exists("revokedAt", false),
		),
		datastore.NewMutation().
			Set("revokedAt", now).
			Set("revokedBy", revokedBy),
		false,
	)
	if err != nil {
		return false, err
	}
	if s.capCache != nil {
		s.capCache.Delete(capCacheKey(accountID, capability))
	}
	return res.Modified > 0, nil
}

func (s *ModerationStore) GetActiveCapabilityRestriction(ctx context.Context, accountID, capability string, now int64) (api.CapabilityRestriction, bool, error) {
	now = s.nowMillis(now)
	load := func(loadCtx context.Context) (cachedCapability, error) {
		ds, err := s.store()
		if err != nil {
			return cachedCapability{}, err
		}
		var doc capabilityRestrictionDoc
		err = ds.Collection(colCapabilityRestrictions).FindOne(
			loadCtx,
			datastore.And(
				datastore.Eq("accountId", accountID),
				datastore.Eq("capability", capability),
			),
			datastore.FindOneOptions{},
			&doc,
		)
		if errors.Is(err, datastore.ErrNotFound) {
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
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	now = s.nowMillis(now)
	var docs []capabilityRestrictionDoc
	if err := ds.Collection(colCapabilityRestrictions).Find(ctx, datastore.Eq("accountId", accountID), datastore.FindOptions{
		Sort: []datastore.SortField{datastore.Desc("issuedAt")},
	}, &docs); err != nil {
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
	ds, err := s.store()
	if err != nil {
		return api.CreditScore{}, err
	}
	var doc creditScoreDoc
	err = ds.Collection(colCreditScores).FindOne(ctx, datastore.Eq("accountId", accountID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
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
	ds, err := s.store()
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
		scoresCol := ds.Collection(colCreditScores)
		ledgerCol := ds.Collection(colCreditScoreLedger)

		var doc creditScoreDoc
		findErr := scoresCol.FindOne(tx, datastore.Eq("accountId", accountID), datastore.FindOneOptions{}, &doc)
		if errors.Is(findErr, datastore.ErrNotFound) {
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
			datastore.Eq("accountId", accountID),
			datastore.NewMutation().
				Set("accountId", doc.AccountID).
				Set("uid", doc.UID).
				Set("score", doc.Score).
				Set("lastPenaltyAt", doc.LastPenaltyAt).
				Set("lastRecoveryAt", doc.LastRecoveryAt).
				Set("updatedAt", doc.UpdatedAt),
			true,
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
		if insErr := ledgerCol.InsertOne(tx, ledDoc); insErr != nil {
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
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	col := ds.Collection(colCreditScoreLedger)
	filter := datastore.Eq("accountId", accountID)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []creditLedgerDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("ledgerId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.CreditLedgerEntry, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPICreditLedger(d))
	}
	return out, total, nil
}

func (s *ModerationStore) CreatePenaltyNotice(ctx context.Context, p api.PenaltyNotice) (api.PenaltyNotice, error) {
	ds, err := s.store()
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
	if err := ds.Collection(colPenaltyNotices).InsertOne(ctx, doc); err != nil {
		return api.PenaltyNotice{}, err
	}
	return toAPIPenaltyNotice(doc), nil
}

func (s *ModerationStore) GetPenaltyNotice(ctx context.Context, penaltyID string) (api.PenaltyNotice, error) {
	ds, err := s.store()
	if err != nil {
		return api.PenaltyNotice{}, err
	}
	var doc penaltyNoticeDoc
	err = ds.Collection(colPenaltyNotices).FindOne(ctx, datastore.Eq("penaltyId", penaltyID), datastore.FindOneOptions{}, &doc)
	if err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.PenaltyNotice{}, api.ErrNotFound
		}
		return api.PenaltyNotice{}, err
	}
	return toAPIPenaltyNotice(doc), nil
}

func (s *ModerationStore) ListPenaltyNotices(ctx context.Context, accountID string, page, pageSize int) ([]api.PenaltyNotice, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	col := ds.Collection(colPenaltyNotices)
	filter := datastore.Eq("accountId", accountID)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []penaltyNoticeDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("penaltyId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.PenaltyNotice, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIPenaltyNotice(d))
	}
	return out, total, nil
}

func (s *ModerationStore) UpdatePenaltyStatus(ctx context.Context, penaltyID, status string, now int64) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	now = s.nowMillis(now)
	_, err = ds.Collection(colPenaltyNotices).UpdateOne(
		ctx,
		datastore.Eq("penaltyId", penaltyID),
		datastore.NewMutation().Set("status", status).Set("updatedAt", now),
		false,
	)
	return err
}

func (s *ModerationStore) CountActivePenalties(ctx context.Context, accountID string, now int64) (int, error) {
	ds, err := s.store()
	if err != nil {
		return 0, err
	}
	now = s.nowMillis(now)
	count, err := ds.Collection(colPenaltyNotices).Count(ctx, datastore.And(
		datastore.Eq("accountId", accountID),
		datastore.Eq("status", api.PenaltyStatusActive),
		datastore.Or(
			datastore.Exists("restrictionExpiresAt", false),
			datastore.Eq("restrictionExpiresAt", nil),
			datastore.Gt("restrictionExpiresAt", now),
		),
	))
	if err != nil {
		return 0, err
	}
	return int(count), nil
}

func (s *ModerationStore) CreateAppeal(ctx context.Context, a api.ModerationAppeal) (api.ModerationAppeal, error) {
	ds, err := s.store()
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
	if err := ds.Collection(colAppeals).InsertOne(ctx, doc); err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) {
			return api.ModerationAppeal{}, api.ErrDuplicateAppeal
		}
		return api.ModerationAppeal{}, err
	}
	return toAPIAppeal(doc), nil
}

func (s *ModerationStore) GetAppeal(ctx context.Context, appealID string) (api.ModerationAppeal, error) {
	ds, err := s.store()
	if err != nil {
		return api.ModerationAppeal{}, err
	}
	var doc moderationAppealDoc
	err = ds.Collection(colAppeals).FindOne(ctx, datastore.Eq("appealId", appealID), datastore.FindOneOptions{}, &doc)
	if err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ModerationAppeal{}, api.ErrNotFound
		}
		return api.ModerationAppeal{}, err
	}
	return toAPIAppeal(doc), nil
}

func (s *ModerationStore) ListMyAppeals(ctx context.Context, accountID string, page, pageSize int) ([]api.ModerationAppeal, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	col := ds.Collection(colAppeals)
	filter := datastore.Eq("accountId", accountID)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []moderationAppealDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("appealId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.ModerationAppeal, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIAppeal(d))
	}
	return out, total, nil
}

func (s *ModerationStore) ListAdminAppeals(ctx context.Context, status string, page, pageSize int) ([]api.ModerationAppeal, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	col := ds.Collection(colAppeals)
	filter := datastore.All()
	if status != "" {
		filter = datastore.Eq("status", status)
	}
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []moderationAppealDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Asc("createdAt"), datastore.Asc("appealId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.ModerationAppeal, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIAppeal(d))
	}
	return out, total, nil
}

func (s *ModerationStore) ResolveAppealRecord(ctx context.Context, appealID, reviewerID, status, note string, now int64) (api.ModerationAppeal, error) {
	ds, err := s.store()
	if err != nil {
		return api.ModerationAppeal{}, err
	}
	now = s.nowMillis(now)
	var doc moderationAppealDoc
	err = ds.Collection(colAppeals).FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("appealId", appealID),
			datastore.Eq("status", api.AppealStatusPending),
		),
		datastore.NewMutation().
			Set("status", status).
			Set("reviewerId", reviewerID).
			Set("resolutionNote", note).
			Set("reviewedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&doc,
	)
	if err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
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
	ds, err := s.store()
	if err != nil {
		return api.MonthlyTransparencyReport{}, err
	}
	report := api.MonthlyTransparencyReport{
		Month:                              month,
		ResolvedByCategory:                 map[string]int64{},
		ResolvedByDecision:                 map[string]int64{},
		CapabilityRestrictionsByCapability: map[string]int64{},
	}
	rangeCond := func(field string) datastore.Filter {
		return datastore.And(datastore.Gte(field, startMs), datastore.Lt(field, endMs))
	}

	// 1. Total user reports filed in month.
	report.TotalReports, err = ds.Collection(colReports).Count(ctx, rangeCond("createdAt"))
	if err != nil {
		return api.MonthlyTransparencyReport{}, err
	}

	// 2. Resolved/dismissed cases breakdown by category and decision.
	var cases []moderationCaseDoc
	if err := ds.Collection(colCases).Find(ctx, datastore.And(
		datastore.In("status", []string{api.CaseStatusResolved, api.CaseStatusDismissed}),
		rangeCond("resolvedAt"),
	), datastore.FindOptions{}, &cases); err != nil {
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
	var restrs []capabilityRestrictionDoc
	if err := ds.Collection(colCapabilityRestrictions).Find(ctx, rangeCond("issuedAt"), datastore.FindOptions{}, &restrs); err != nil {
		return api.MonthlyTransparencyReport{}, err
	}
	for _, r := range restrs {
		report.CapabilityRestrictionsIssued++
		report.CapabilityRestrictionsByCapability[r.Capability]++
	}

	// 4. Discipline Jury cases settled in month.
	var juryCases []juryCaseDoc
	if err := ds.Collection(colJuryCases).Find(ctx, datastore.And(
		datastore.Eq("status", api.JuryCaseSettled),
		rangeCond("settledAt"),
	), datastore.FindOptions{}, &juryCases); err != nil {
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
	var appeals []moderationAppealDoc
	if err := ds.Collection(colAppeals).Find(ctx, datastore.And(
		datastore.In("status", []string{api.AppealStatusApproved, api.AppealStatusRejected}),
		rangeCond("reviewedAt"),
	), datastore.FindOptions{}, &appeals); err != nil {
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
	report.CommunityNotesPublished, err = ds.Collection(colCommunityNotes).Count(ctx, datastore.And(
		datastore.Eq("status", api.NoteStatusHelpful),
		rangeCond("publishedAt"),
	))
	if err != nil {
		return api.MonthlyTransparencyReport{}, err
	}

	return report, nil
}
