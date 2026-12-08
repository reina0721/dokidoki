package store

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/internal/ledger"
)

func (s *GrowthStore) loadAccountDoc(ctx context.Context, col datastore.Collection, accountID string) (accountDoc, bool, error) {
	var doc accountDoc
	err := col.FindOne(ctx, datastore.Eq("_id", accountID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return accountDoc{
			ID:                 accountID,
			AccountID:          accountID,
			UnlockedPartitions: []string{},
		}, false, nil
	}
	if err != nil {
		return accountDoc{}, false, err
	}
	if doc.UnlockedPartitions == nil {
		doc.UnlockedPartitions = []string{}
	}
	return doc, true, nil
}

// applyExpDeltaInTx atomically applies delta EXP to growth-accounts, recalculates
// LV0-LV6 level, and records an immutable row in growth-exp-ledger.
func (s *GrowthStore) applyExpDeltaInTx(
	txCtx context.Context,
	accountID string,
	uid int64,
	action string,
	delta int64,
	dayKey string,
	refID string,
	reason string,
	cfg config.Settings,
	now int64,
) (prevLevel, newLevel int, newTotalExp int64, eventID string, err error) {
	acctCol, err := s.colPrimary(colAccounts)
	if err != nil {
		return 0, 0, 0, "", err
	}
	ledgerCol, err := s.colPrimary(colExpLedger)
	if err != nil {
		return 0, 0, 0, "", err
	}
	existing, found, err := s.loadAccountDoc(txCtx, acctCol, accountID)
	if err != nil {
		return 0, 0, 0, "", err
	}
	prevLevel = ledger.ComputeLevel(existing.TotalExp, cfg.LevelThresholds)
	newTotalExp = existing.TotalExp + delta
	if newTotalExp < 0 {
		newTotalExp = 0
	}
	newLevel = ledger.ComputeLevel(newTotalExp, cfg.LevelThresholds)

	outUID := existing.UID
	if uid > 0 {
		outUID = uid
	}
	if !found {
		newDoc := accountDoc{
			ID:                 accountID,
			AccountID:          accountID,
			UID:                outUID,
			TotalExp:           newTotalExp,
			Level:              newLevel,
			UnlockedPartitions: []string{},
			UpdatedAt:          now,
		}
		if insErr := acctCol.InsertOne(txCtx, newDoc); insErr != nil {
			return 0, 0, 0, "", insErr
		}
	} else {
		mut := datastore.NewMutation().
			Set("totalExp", newTotalExp).
			Set("level", newLevel).
			Set("updatedAt", now)
		if outUID > 0 {
			mut = mut.Set("uid", outUID)
		}
		if _, upErr := acctCol.UpdateOne(txCtx, datastore.Eq("_id", accountID), mut, false); upErr != nil {
			return 0, 0, 0, "", upErr
		}
	}

	eventID, err = newID(now)
	if err != nil {
		return 0, 0, 0, "", err
	}
	err = ledgerCol.InsertOne(txCtx, expLedgerDoc{
		EventID:      eventID,
		AccountID:    accountID,
		Action:       action,
		Amount:       delta,
		DayKey:       dayKey,
		RefID:        refID,
		BalanceAfter: newTotalExp,
		LevelAfter:   newLevel,
		Reason:       reason,
		CreatedAt:    now,
	})
	if err != nil {
		return 0, 0, 0, "", err
	}
	return prevLevel, newLevel, newTotalExp, eventID, nil
}

// AwardExp implements growth.exp@1 with daily action caps and automatic LV0-LV6 promotion.
func (s *GrowthStore) AwardExp(ctx context.Context, accountID, action, refID string, now int64) (api.ExpAwardResult, error) {
	accountID = strings.TrimSpace(accountID)
	act := api.NormalizeSlug(action)
	if accountID == "" || act == "" {
		return api.ExpAwardResult{}, api.ErrInvalidExpAction
	}
	cfg := s.settings(ctx)
	baseAmount, hasAction := cfg.ExpPerAction[act]
	if !hasAction || baseAmount <= 0 {
		return api.ExpAwardResult{}, api.ErrInvalidExpAction
	}
	dailyCap := cfg.DailyExpCaps[act]
	now = s.nowMilli(now)
	dayKey := ledger.UTCDateString(now)

	var out api.ExpAwardResult
	err := s.withTxRetry(ctx, func(txCtx context.Context) error {
		out = api.ExpAwardResult{}
		dailyCol, colErr := s.colPrimary(colDailyExp)
		if colErr != nil {
			return colErr
		}
		acctCol, colErr := s.colPrimary(colAccounts)
		if colErr != nil {
			return colErr
		}

		var daily dailyExpDoc
		findErr := dailyCol.FindOne(txCtx, datastore.And(
			datastore.Eq("accountId", accountID),
			datastore.Eq("dayKey", dayKey),
			datastore.Eq("action", act),
		), datastore.FindOneOptions{}, &daily)
		hasDaily := false
		switch {
		case findErr == nil:
			hasDaily = true
		case errors.Is(findErr, datastore.ErrNotFound):
			hasDaily = false
		default:
			return findErr
		}

		grant := baseAmount
		var newEarned int64
		if dailyCap > 0 {
			remainingBefore := max(dailyCap-daily.Earned, 0)
			if remainingBefore <= 0 {
				acct, _, acctErr := s.loadAccountDoc(txCtx, acctCol, accountID)
				if acctErr != nil {
					return acctErr
				}
				lvl := ledger.ComputeLevel(acct.TotalExp, cfg.LevelThresholds)
				out = api.ExpAwardResult{
					Awarded:        0,
					TotalExp:       acct.TotalExp,
					Level:          lvl,
					PreviousLevel:  lvl,
					Promoted:       false,
					DailyRemaining: 0,
					Capped:         true,
				}
				return nil
			}
			grant = min(baseAmount, remainingBefore)
			newEarned = daily.Earned + grant
		} else {
			newEarned = daily.Earned + grant
		}

		if hasDaily {
			filter := datastore.And(
				datastore.Eq("accountId", accountID),
				datastore.Eq("dayKey", dayKey),
				datastore.Eq("action", act),
			)
			if dailyCap > 0 {
				filter = datastore.And(filter, datastore.Lte("earned", dailyCap-grant))
			}
			res, upErr := dailyCol.UpdateOne(txCtx, filter, datastore.NewMutation().
				Inc("earned", grant).
				Set("updatedAt", now), false)
			if upErr != nil {
				return upErr
			}
			if res.Matched == 0 {
				acct, _, acctErr := s.loadAccountDoc(txCtx, acctCol, accountID)
				if acctErr != nil {
					return acctErr
				}
				lvl := ledger.ComputeLevel(acct.TotalExp, cfg.LevelThresholds)
				out = api.ExpAwardResult{
					Awarded:        0,
					TotalExp:       acct.TotalExp,
					Level:          lvl,
					PreviousLevel:  lvl,
					Promoted:       false,
					DailyRemaining: 0,
					Capped:         true,
				}
				return nil
			}
		} else {
			if insErr := dailyCol.InsertOne(txCtx, dailyExpDoc{
				AccountID: accountID,
				DayKey:    dayKey,
				Action:    act,
				Earned:    grant,
				UpdatedAt: now,
			}); insErr != nil {
				return insErr
			}
		}

		prevLvl, newLvl, newTotal, _, expErr := s.applyExpDeltaInTx(
			txCtx, accountID, 0, act, grant, dayKey, strings.TrimSpace(refID), "", cfg, now,
		)
		if expErr != nil {
			return expErr
		}
		var rem int64
		capped := false
		if dailyCap > 0 {
			rem = max(dailyCap-newEarned, 0)
			capped = rem == 0
		}
		out = api.ExpAwardResult{
			Awarded:        grant,
			TotalExp:       newTotal,
			Level:          newLvl,
			PreviousLevel:  prevLvl,
			Promoted:       newLvl > prevLvl,
			DailyRemaining: rem,
			Capped:         capped,
		}
		return nil
	})
	if err != nil {
		return api.ExpAwardResult{}, err
	}
	if out.Awarded > 0 {
		s.invalidateLevel(accountID)
	}
	return out, nil
}

// GetAccountLevel returns the account's current LV0-LV6 level using bounded hotcache.
func (s *GrowthStore) GetAccountLevel(ctx context.Context, accountID string) (int, error) {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return api.MinLevel, nil
	}
	load := func(c context.Context) (int, error) {
		col, err := s.colRead(colAccounts)
		if err != nil {
			return 0, err
		}
		doc, found, err := s.loadAccountDoc(c, col, accountID)
		if err != nil {
			return 0, err
		}
		if !found {
			return api.MinLevel, nil
		}
		cfg := s.settings(c)
		return ledger.ComputeLevel(doc.TotalExp, cfg.LevelThresholds), nil
	}
	if s.levelCache == nil {
		return load(ctx)
	}
	val, err := s.levelCache.GetOrLoad(ctx, accountID, func(c context.Context) (hotcache.Entry, error) {
		lvl, loadErr := load(c)
		if loadErr != nil {
			return hotcache.Entry{}, loadErr
		}
		return hotcache.Entry{Value: lvl}, nil
	})
	if err != nil {
		return 0, err
	}
	lvl, ok := val.(int)
	if !ok {
		return load(ctx)
	}
	return lvl, nil
}

// GetAccount returns the user's complete growth profile and today's daily EXP progress.
func (s *GrowthStore) GetAccount(ctx context.Context, accountID string, uid int64, now int64) (api.GrowthAccount, error) {
	now = s.nowMilli(now)
	today := ledger.UTCDateString(now)
	cfg := s.settings(ctx)

	acctCol, err := s.colPrimary(colAccounts)
	if err != nil {
		return api.GrowthAccount{}, err
	}
	dailyCol, err := s.colPrimary(colDailyExp)
	if err != nil {
		return api.GrowthAccount{}, err
	}

	doc, _, err := s.loadAccountDoc(ctx, acctCol, accountID)
	if err != nil {
		return api.GrowthAccount{}, err
	}
	outUID := doc.UID
	if outUID == 0 {
		outUID = uid
	}
	lvl := ledger.ComputeLevel(doc.TotalExp, cfg.LevelThresholds)
	nextExp, toNext := ledger.NextLevelThreshold(doc.TotalExp, lvl, cfg.LevelThresholds)

	earnedToday := make(map[string]int64)
	var dailyRows []dailyExpDoc
	if err := dailyCol.Find(ctx, datastore.And(
		datastore.Eq("accountId", accountID),
		datastore.Eq("dayKey", today),
	), datastore.FindOptions{}, &dailyRows); err != nil {
		return api.GrowthAccount{}, err
	}
	for _, row := range dailyRows {
		earnedToday[row.Action] = row.Earned
	}

	caps := make(map[string]int64, len(cfg.DailyExpCaps))
	maps.Copy(caps, cfg.DailyExpCaps)

	return api.GrowthAccount{
		AccountID:          accountID,
		UID:                outUID,
		TotalExp:           doc.TotalExp,
		Level:              lvl,
		NextLevelExp:       nextExp,
		ExpToNextLevel:     toNext,
		IsFormalMember:     doc.IsFormalMember,
		UnlockedPartitions: slices.Clone(doc.UnlockedPartitions),
		RetroactiveCards:   doc.RetroactiveCards,
		CurrentStreak:      doc.CurrentStreak,
		LongestStreak:      doc.LongestStreak,
		LastCheckinDay:     doc.LastCheckinDay,
		DailyEarnedToday:   earnedToday,
		DailyCaps:          caps,
		UpdatedAt:          doc.UpdatedAt,
	}, nil
}

// GetPublicLevel returns a user's public LV0-LV6 badge and optional equipped fan medal.
func (s *GrowthStore) GetPublicLevel(ctx context.Context, accountID string, uid int64, now int64) (api.PublicLevelBadge, error) {
	acctCol, err := s.colRead(colAccounts)
	if err != nil {
		return api.PublicLevelBadge{}, err
	}
	doc, _, err := s.loadAccountDoc(ctx, acctCol, accountID)
	if err != nil {
		return api.PublicLevelBadge{}, err
	}
	cfg := s.settings(ctx)
	lvl := ledger.ComputeLevel(doc.TotalExp, cfg.LevelThresholds)
	outUID := doc.UID
	if outUID == 0 {
		outUID = uid
	}
	var medal *api.EquippedFanMedal
	if medals, mErr := s.BatchEquippedMedals(ctx, []string{accountID}); mErr == nil {
		if m, ok := medals[accountID]; ok {
			copyMedal := m
			medal = &copyMedal
		}
	}
	return api.PublicLevelBadge{
		AccountID:          accountID,
		UID:                outUID,
		Level:              lvl,
		TotalExp:           doc.TotalExp,
		IsFormalMember:     doc.IsFormalMember,
		UnlockedPartitions: slices.Clone(doc.UnlockedPartitions),
		EquippedMedal:      medal,
	}, nil
}

// ListExpLedger returns paginated immutable EXP ledger entries for an account.
func (s *GrowthStore) ListExpLedger(ctx context.Context, q api.ExpLedgerQuery) ([]api.ExpLedgerEntry, int64, error) {
	page, pageSize := normalizePagination(q.Page, q.PageSize)
	col, err := s.colRead(colExpLedger)
	if err != nil {
		return nil, 0, err
	}
	filter := datastore.Eq("accountId", q.AccountID)
	if act := api.NormalizeSlug(q.Action); act != "" {
		filter = datastore.And(filter, datastore.Eq("action", act))
	}
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.ExpLedgerEntry{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	var docs []expLedgerDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("eventId")},
		Skip:  skip,
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	rows := make([]api.ExpLedgerEntry, 0, len(docs))
	for _, d := range docs {
		rows = append(rows, toExpLedgerEntry(d))
	}
	return rows, total, nil
}

// AdminAdjustExp applies an audited administrative EXP delta and updates LV0-LV6 level.
func (s *GrowthStore) AdminAdjustExp(ctx context.Context, in api.AdminAdjustExpInput) (api.AdminAdjustExpOutcome, error) {
	if in.TargetAccountID == "" || in.Delta == 0 || in.Delta > api.MaxAdminExpDelta || in.Delta < -api.MaxAdminExpDelta {
		return api.AdminAdjustExpOutcome{}, api.ErrInvalidInput
	}
	reason := strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(reason) > api.MaxReasonRunes {
		return api.AdminAdjustExpOutcome{}, api.ErrInvalidInput
	}
	now := s.nowMilli(in.Now)
	dayKey := ledger.UTCDateString(now)
	cfg := s.settings(ctx)

	var out api.AdminAdjustExpOutcome
	err := s.withTxRetry(ctx, func(txCtx context.Context) error {
		prevLvl, newLvl, newTotal, eventID, expErr := s.applyExpDeltaInTx(
			txCtx,
			in.TargetAccountID,
			in.TargetUID,
			api.ExpActionAdminAdjust,
			in.Delta,
			dayKey,
			in.AdminAccountID,
			reason,
			cfg,
			now,
		)
		if expErr != nil {
			return expErr
		}
		out = api.AdminAdjustExpOutcome{
			AccountID:     in.TargetAccountID,
			UID:           in.TargetUID,
			Delta:         in.Delta,
			TotalExp:      newTotal,
			PreviousLevel: prevLvl,
			Level:         newLvl,
			EventID:       eventID,
			Reason:        reason,
			AdjustedAt:    now,
		}
		return nil
	})
	if err != nil {
		return api.AdminAdjustExpOutcome{}, err
	}
	s.invalidateLevel(in.TargetAccountID)
	return out, nil
}
