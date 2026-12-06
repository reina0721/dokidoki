package store

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/internal/ledger"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (s *GrowthStore) loadAccountDoc(ctx context.Context, col *mongo.Collection, accountID string) (accountDoc, bool, error) {
	var doc accountDoc
	err := col.FindOne(ctx, bson.M{"_id": accountID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
		if _, insErr := acctCol.InsertOne(txCtx, newDoc); insErr != nil {
			return 0, 0, 0, "", insErr
		}
	} else {
		setFields := bson.M{
			"totalExp":  newTotalExp,
			"level":     newLevel,
			"updatedAt": now,
		}
		if outUID > 0 {
			setFields["uid"] = outUID
		}
		if _, upErr := acctCol.UpdateOne(txCtx, bson.M{"_id": accountID}, bson.M{"$set": setFields}); upErr != nil {
			return 0, 0, 0, "", upErr
		}
	}

	eventID, err = newID(now)
	if err != nil {
		return 0, 0, 0, "", err
	}
	_, err = ledgerCol.InsertOne(txCtx, expLedgerDoc{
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
		findErr := dailyCol.FindOne(txCtx, bson.M{
			"accountId": accountID,
			"dayKey":    dayKey,
			"action":    act,
		}).Decode(&daily)
		hasDaily := false
		switch {
		case findErr == nil:
			hasDaily = true
		case errors.Is(findErr, mongo.ErrNoDocuments):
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
			filter := bson.M{
				"accountId": accountID,
				"dayKey":    dayKey,
				"action":    act,
			}
			if dailyCap > 0 {
				filter["earned"] = bson.M{"$lte": dailyCap - grant}
			}
			res, upErr := dailyCol.UpdateOne(txCtx, filter, bson.M{
				"$inc": bson.M{"earned": grant},
				"$set": bson.M{"updatedAt": now},
			})
			if upErr != nil {
				return upErr
			}
			if res.MatchedCount == 0 {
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
			if _, insErr := dailyCol.InsertOne(txCtx, dailyExpDoc{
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
	cur, err := dailyCol.Find(ctx, bson.M{"accountId": accountID, "dayKey": today})
	if err != nil {
		return api.GrowthAccount{}, err
	}
	defer func() {
		// Cursor close errors cannot alter already decoded daily EXP totals.
		_ = cur.Close(ctx)
	}()
	for cur.Next(ctx) {
		var row dailyExpDoc
		if decErr := cur.Decode(&row); decErr != nil {
			return api.GrowthAccount{}, decErr
		}
		earnedToday[row.Action] = row.Earned
	}
	if err := cur.Err(); err != nil {
		return api.GrowthAccount{}, err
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
	filter := bson.M{"accountId": q.AccountID}
	if act := api.NormalizeSlug(q.Action); act != "" {
		filter["action"] = act
	}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.ExpLedgerEntry{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "eventId", Value: -1}}).
		SetSkip(skip).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close errors cannot alter already decoded EXP ledger pages.
		_ = cur.Close(ctx)
	}()
	rows := make([]api.ExpLedgerEntry, 0, pageSize)
	for cur.Next(ctx) {
		var d expLedgerDoc
		if decErr := cur.Decode(&d); decErr != nil {
			return nil, 0, decErr
		}
		rows = append(rows, toExpLedgerEntry(d))
	}
	if err := cur.Err(); err != nil {
		return nil, 0, err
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
