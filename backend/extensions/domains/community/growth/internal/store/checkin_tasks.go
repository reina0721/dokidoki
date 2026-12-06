package store

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/internal/ledger"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (s *GrowthStore) loadAllCheckinDays(ctx context.Context, col *mongo.Collection, accountID string) ([]string, error) {
	cur, err := col.Find(ctx, bson.M{"accountId": accountID}, options.Find().SetProjection(bson.M{"dayKey": 1}))
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close errors cannot alter already collected check-in day keys.
		_ = cur.Close(ctx)
	}()
	var days []string
	for cur.Next(ctx) {
		var row struct {
			DayKey string `bson:"dayKey"`
		}
		if decErr := cur.Decode(&row); decErr != nil {
			return nil, decErr
		}
		if row.DayKey != "" {
			days = append(days, row.DayKey)
		}
	}
	if err := cur.Err(); err != nil {
		return nil, err
	}
	return days, nil
}

// CheckIn records an idempotent daily check-in, computes consecutive streaks,
// and atomically awards base + milestone EXP and virtual coins.
func (s *GrowthStore) CheckIn(ctx context.Context, accountID string, uid int64, now int64) (api.CheckinOutcome, error) {
	now = s.nowMilli(now)
	today := ledger.UTCDateString(now)
	monthKey := ledger.UTCMonthString(now)
	cfg := s.settings(ctx)

	var out api.CheckinOutcome
	err := s.withTxRetry(ctx, func(txCtx context.Context) error {
		out = api.CheckinOutcome{DayKey: today}
		chkCol, colErr := s.colPrimary(colCheckins)
		if colErr != nil {
			return colErr
		}
		acctCol, colErr := s.colPrimary(colAccounts)
		if colErr != nil {
			return colErr
		}
		coinCol, colErr := s.colPrimary(colCoinAccounts)
		if colErr != nil {
			return colErr
		}

		var existing checkinDoc
		findErr := chkCol.FindOne(txCtx, bson.M{"accountId": accountID, "dayKey": today}).Decode(&existing)
		if findErr == nil {
			acctDoc, _, acctErr := s.loadAccountDoc(txCtx, acctCol, accountID)
			if acctErr != nil {
				return acctErr
			}
			coinDoc, _, coinErr := s.loadCoinAccount(txCtx, coinCol, accountID)
			if coinErr != nil {
				return coinErr
			}
			out = api.CheckinOutcome{
				DayKey:           today,
				AlreadyCheckedIn: true,
				CurrentStreak:    acctDoc.CurrentStreak,
				LongestStreak:    acctDoc.LongestStreak,
				TotalExp:         acctDoc.TotalExp,
				Level:            ledger.ComputeLevel(acctDoc.TotalExp, cfg.LevelThresholds),
				CoinBalance:      coinDoc.Balance,
			}
			return nil
		}
		if !errors.Is(findErr, mongo.ErrNoDocuments) {
			return findErr
		}

		prevDays, daysErr := s.loadAllCheckinDays(txCtx, chkCol, accountID)
		if daysErr != nil {
			return daysErr
		}
		allDays := append(prevDays, today)
		curStreak, longestStreak := ledger.ComputeStreaks(allDays, today)

		baseExp, mExp, baseCoins, mCoins := ledger.ComputeCheckinRewards(curStreak, cfg)
		totalExpAward := baseExp + mExp
		totalCoinAward := baseCoins + mCoins

		if _, insErr := chkCol.InsertOne(txCtx, checkinDoc{
			AccountID:    accountID,
			UID:          uid,
			DayKey:       today,
			MonthKey:     monthKey,
			Retroactive:  false,
			StreakAfter:  curStreak,
			ExpAwarded:   totalExpAward,
			CoinsAwarded: totalCoinAward,
			CreatedAt:    now,
		}); insErr != nil {
			return insErr
		}

		var (
			newTotalExp int64
			newLevel    int
		)
		if totalExpAward > 0 {
			var expErr error
			_, newLevel, newTotalExp, _, expErr = s.applyExpDeltaInTx(
				txCtx, accountID, uid, api.ExpActionCheckin, totalExpAward, today, today, "", cfg, now,
			)
			if expErr != nil {
				return expErr
			}
		} else {
			acctDoc, _, acctErr := s.loadAccountDoc(txCtx, acctCol, accountID)
			if acctErr != nil {
				return acctErr
			}
			newTotalExp = acctDoc.TotalExp
			newLevel = ledger.ComputeLevel(acctDoc.TotalExp, cfg.LevelThresholds)
		}

		// Persist streak metadata on growth-accounts.
		if _, upErr := acctCol.UpdateOne(
			txCtx,
			bson.M{"_id": accountID},
			bson.M{
				"$setOnInsert": bson.M{
					"accountId":          accountID,
					"unlockedPartitions": []string{},
				},
				"$set": bson.M{
					"uid":            uid,
					"currentStreak":  curStreak,
					"longestStreak":  longestStreak,
					"lastCheckinDay": today,
					"updatedAt":      now,
				},
			},
			options.UpdateOne().SetUpsert(true),
		); upErr != nil {
			return upErr
		}

		var coinBalance int64
		if totalCoinAward > 0 {
			credRes, credErr := s.creditCoinsInTx(txCtx, api.CoinTransferInput{
				AccountID:      accountID,
				Counterparty:   api.SystemTreasuryAcct,
				Amount:         totalCoinAward,
				Reason:         api.CoinReasonCheckin,
				RefKind:        "checkin",
				RefID:          today,
				IdempotencyKey: "checkin:" + accountID + ":" + today,
				Now:            now,
			})
			if credErr != nil {
				return credErr
			}
			coinBalance = credRes.BalanceAfter
		} else {
			coinDoc, _, coinErr := s.loadCoinAccount(txCtx, coinCol, accountID)
			if coinErr != nil {
				return coinErr
			}
			coinBalance = coinDoc.Balance
		}

		out = api.CheckinOutcome{
			DayKey:           today,
			AlreadyCheckedIn: false,
			CurrentStreak:    curStreak,
			LongestStreak:    longestStreak,
			ExpAwarded:       totalExpAward,
			MilestoneExp:     mExp,
			CoinsAwarded:     totalCoinAward,
			MilestoneCoins:   mCoins,
			TotalExp:         newTotalExp,
			Level:            newLevel,
			CoinBalance:      coinBalance,
		}
		return nil
	})
	if err != nil {
		return api.CheckinOutcome{}, err
	}
	if !out.AlreadyCheckedIn && out.ExpAwarded > 0 {
		s.invalidateLevel(accountID)
	}
	return out, nil
}

// RetroactiveCheckIn atomically consumes 1 retroactiveCard (or configured coin cost)
// to fill a missed day within the configured retroactive window and repairs streaks.
func (s *GrowthStore) RetroactiveCheckIn(ctx context.Context, in api.RetroactiveCheckinInput) (api.RetroactiveCheckinOutcome, error) {
	now := s.nowMilli(in.Now)
	today := ledger.UTCDateString(now)
	cfg := s.settings(ctx)

	targetDay := strings.TrimSpace(in.DayKey)
	if !ledger.ValidateRetroactiveDay(targetDay, today, cfg.RetroactiveWindowDays) {
		return api.RetroactiveCheckinOutcome{}, api.ErrInvalidRetroactiveDay
	}
	payMethod := api.NormalizeSlug(in.PaymentMethod)
	if payMethod == "" {
		payMethod = api.RetroPayAuto
	}
	if payMethod != api.RetroPayAuto && payMethod != api.RetroPayCard && payMethod != api.RetroPayCoins {
		return api.RetroactiveCheckinOutcome{}, api.ErrInvalidInput
	}

	var out api.RetroactiveCheckinOutcome
	err := s.withTxRetry(ctx, func(txCtx context.Context) error {
		out = api.RetroactiveCheckinOutcome{}
		chkCol, colErr := s.colPrimary(colCheckins)
		if colErr != nil {
			return colErr
		}
		acctCol, colErr := s.colPrimary(colAccounts)
		if colErr != nil {
			return colErr
		}
		coinCol, colErr := s.colPrimary(colCoinAccounts)
		if colErr != nil {
			return colErr
		}

		var existing checkinDoc
		findErr := chkCol.FindOne(txCtx, bson.M{"accountId": in.AccountID, "dayKey": targetDay}).Decode(&existing)
		if findErr == nil {
			return api.ErrAlreadyCheckedIn
		}
		if !errors.Is(findErr, mongo.ErrNoDocuments) {
			return findErr
		}

		var (
			paidWith   string
			coinsSpent int64
			cardsLeft  int64
			coinBal    int64
		)
		usedCard := false
		if payMethod == api.RetroPayCard || payMethod == api.RetroPayAuto {
			var updatedAcct accountDoc
			cardErr := acctCol.FindOneAndUpdate(
				txCtx,
				bson.M{"_id": in.AccountID, "retroactiveCards": bson.M{"$gte": int64(1)}},
				bson.M{
					"$inc": bson.M{"retroactiveCards": int64(-1)},
					"$set": bson.M{"updatedAt": now},
				},
				options.FindOneAndUpdate().SetReturnDocument(options.After),
			).Decode(&updatedAcct)
			if cardErr == nil {
				usedCard = true
				paidWith = api.RetroPayCard
				cardsLeft = updatedAcct.RetroactiveCards
				coinDoc, _, coinErr := s.loadCoinAccount(txCtx, coinCol, in.AccountID)
				if coinErr != nil {
					return coinErr
				}
				coinBal = coinDoc.Balance
			} else if errors.Is(cardErr, mongo.ErrNoDocuments) {
				if payMethod == api.RetroPayCard {
					return api.ErrInsufficientRetroactiveCard
				}
			} else {
				return cardErr
			}
		}

		if !usedCard {
			debRes, debErr := s.debitCoinsInTx(txCtx, api.CoinTransferInput{
				AccountID:      in.AccountID,
				Counterparty:   api.SystemBurnAcct,
				Amount:         cfg.RetroactiveCoinCost,
				Reason:         api.CoinReasonRetroactiveCard,
				RefKind:        "checkin_retroactive",
				RefID:          targetDay,
				IdempotencyKey: "retroactive:" + in.AccountID + ":" + targetDay,
				Now:            now,
			})
			if debErr != nil {
				return debErr
			}
			paidWith = api.RetroPayCoins
			coinsSpent = cfg.RetroactiveCoinCost
			coinBal = debRes.BalanceAfter
			acctDoc, _, acctErr := s.loadAccountDoc(txCtx, acctCol, in.AccountID)
			if acctErr != nil {
				return acctErr
			}
			cardsLeft = acctDoc.RetroactiveCards
		}

		prevDays, daysErr := s.loadAllCheckinDays(txCtx, chkCol, in.AccountID)
		if daysErr != nil {
			return daysErr
		}
		allDays := append(prevDays, targetDay)
		curStreak, longestStreak := ledger.ComputeStreaks(allDays, today)

		expAward := cfg.CheckinBaseExp
		if _, insErr := chkCol.InsertOne(txCtx, checkinDoc{
			AccountID:    in.AccountID,
			UID:          in.UID,
			DayKey:       targetDay,
			MonthKey:     targetDay[:7],
			Retroactive:  true,
			StreakAfter:  curStreak,
			ExpAwarded:   expAward,
			CoinsAwarded: 0,
			CreatedAt:    now,
		}); insErr != nil {
			return insErr
		}

		var (
			totalExp int64
			newLevel int
		)
		if expAward > 0 {
			var expErr error
			_, newLevel, totalExp, _, expErr = s.applyExpDeltaInTx(
				txCtx, in.AccountID, in.UID, api.ExpActionCheckinRetro, expAward, today, targetDay, "", cfg, now,
			)
			if expErr != nil {
				return expErr
			}
		} else {
			acctDoc, _, acctErr := s.loadAccountDoc(txCtx, acctCol, in.AccountID)
			if acctErr != nil {
				return acctErr
			}
			totalExp = acctDoc.TotalExp
			newLevel = ledger.ComputeLevel(acctDoc.TotalExp, cfg.LevelThresholds)
		}

		if _, upErr := acctCol.UpdateOne(
			txCtx,
			bson.M{"_id": in.AccountID},
			bson.M{"$set": bson.M{
				"currentStreak": curStreak,
				"longestStreak": longestStreak,
				"updatedAt":     now,
			}},
		); upErr != nil {
			return upErr
		}

		out = api.RetroactiveCheckinOutcome{
			DayKey:           targetDay,
			PaidWith:         paidWith,
			CoinsSpent:       coinsSpent,
			RetroactiveCards: cardsLeft,
			CurrentStreak:    curStreak,
			LongestStreak:    longestStreak,
			ExpAwarded:       expAward,
			TotalExp:         totalExp,
			Level:            newLevel,
			CoinBalance:      coinBal,
		}
		return nil
	})
	if err != nil {
		return api.RetroactiveCheckinOutcome{}, err
	}
	if out.ExpAwarded > 0 {
		s.invalidateLevel(in.AccountID)
	}
	return out, nil
}

// GetCheckinCalendar returns all check-in records for a UTC month (YYYY-MM) and streak stats.
func (s *GrowthStore) GetCheckinCalendar(ctx context.Context, accountID string, month string, now int64) (api.CheckinCalendar, error) {
	now = s.nowMilli(now)
	today := ledger.UTCDateString(now)
	monthKey := ledger.UTCMonthString(now)
	if strings.TrimSpace(month) != "" {
		parsed, ok := ledger.ParseMonthKey(month)
		if !ok {
			return api.CheckinCalendar{}, api.ErrInvalidInput
		}
		monthKey = parsed
	}

	chkCol, err := s.colRead(colCheckins)
	if err != nil {
		return api.CheckinCalendar{}, err
	}
	acctCol, err := s.colRead(colAccounts)
	if err != nil {
		return api.CheckinCalendar{}, err
	}

	acctDoc, _, err := s.loadAccountDoc(ctx, acctCol, accountID)
	if err != nil {
		return api.CheckinCalendar{}, err
	}
	cur, err := chkCol.Find(
		ctx,
		bson.M{"accountId": accountID, "monthKey": monthKey},
		options.Find().SetSort(bson.D{{Key: "dayKey", Value: 1}}),
	)
	if err != nil {
		return api.CheckinCalendar{}, err
	}
	defer func() {
		// Cursor close errors cannot alter already decoded check-in calendar rows.
		_ = cur.Close(ctx)
	}()
	records := []api.CheckinRecord{}
	checkedInToday := acctDoc.LastCheckinDay == today
	for cur.Next(ctx) {
		var d checkinDoc
		if decErr := cur.Decode(&d); decErr != nil {
			return api.CheckinCalendar{}, decErr
		}
		if d.DayKey == today {
			checkedInToday = true
		}
		records = append(records, toCheckinRecord(d))
	}
	if err := cur.Err(); err != nil {
		return api.CheckinCalendar{}, err
	}

	return api.CheckinCalendar{
		Month:            monthKey,
		Records:          records,
		CurrentStreak:    acctDoc.CurrentStreak,
		LongestStreak:    acctDoc.LongestStreak,
		RetroactiveCards: acctDoc.RetroactiveCards,
		CheckedInToday:   checkedInToday,
	}, nil
}

func taskPeriodKey(kind string, now int64) string {
	if kind == api.TaskKindNovice {
		return api.TaskPeriodLifetime
	}
	return ledger.UTCDateString(now)
}

func validateTaskDefFields(kind, title, desc, actionKey string, targetCount, expReward, coinReward int64) (string, string, string, string, error) {
	k := api.NormalizeSlug(kind)
	if !api.ValidTaskKind(k) {
		return "", "", "", "", api.ErrInvalidInput
	}
	t := strings.TrimSpace(title)
	if t == "" || utf8.RuneCountInString(t) > api.MaxTaskTitleRunes {
		return "", "", "", "", api.ErrInvalidInput
	}
	d := strings.TrimSpace(desc)
	if utf8.RuneCountInString(d) > api.MaxTaskDescRunes {
		return "", "", "", "", api.ErrInvalidInput
	}
	act := api.NormalizeSlug(actionKey)
	if !api.ValidCategorySlug(act) {
		return "", "", "", "", api.ErrInvalidInput
	}
	if targetCount < 1 || targetCount > 10000 || expReward < 0 || expReward > 50000 || coinReward < 0 || coinReward > 10000 {
		return "", "", "", "", api.ErrInvalidInput
	}
	return k, t, d, act, nil
}

// ListTaskDefs lists admin or active task definitions filtered by optional kind.
func (s *GrowthStore) ListTaskDefs(ctx context.Context, kind string, activeOnly bool) ([]api.TaskDef, error) {
	col, err := s.colRead(colTaskDefs)
	if err != nil {
		return nil, err
	}
	filter := bson.M{}
	if k := api.NormalizeSlug(kind); k != "" {
		if !api.ValidTaskKind(k) {
			return nil, api.ErrInvalidInput
		}
		filter["kind"] = k
	}
	if activeOnly {
		filter["active"] = true
	}
	cur, err := col.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "kind", Value: 1}, {Key: "createdAt", Value: 1}}))
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close errors cannot alter already decoded task definition rows.
		_ = cur.Close(ctx)
	}()
	rows := []api.TaskDef{}
	for cur.Next(ctx) {
		var d taskDefDoc
		if decErr := cur.Decode(&d); decErr != nil {
			return nil, decErr
		}
		rows = append(rows, toTaskDef(d))
	}
	if err := cur.Err(); err != nil {
		return nil, err
	}
	return rows, nil
}

// CreateTaskDef inserts a new novice or daily task definition.
func (s *GrowthStore) CreateTaskDef(ctx context.Context, in api.CreateTaskDefInput) (api.TaskDef, error) {
	kind, title, desc, actionKey, err := validateTaskDefFields(in.Kind, in.Title, in.Description, in.ActionKey, in.TargetCount, in.ExpReward, in.CoinReward)
	if err != nil {
		return api.TaskDef{}, err
	}
	col, err := s.colPrimary(colTaskDefs)
	if err != nil {
		return api.TaskDef{}, err
	}
	now := s.nowMilli(in.Now)
	taskID := strings.TrimSpace(in.TaskID)
	if taskID == "" {
		taskID, err = newID(now)
		if err != nil {
			return api.TaskDef{}, err
		}
	}
	doc := taskDefDoc{
		TaskID:      taskID,
		Kind:        kind,
		Title:       title,
		Description: desc,
		ActionKey:   actionKey,
		TargetCount: in.TargetCount,
		ExpReward:   in.ExpReward,
		CoinReward:  in.CoinReward,
		Active:      in.Active,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if _, err := col.InsertOne(ctx, doc); err != nil {
		return api.TaskDef{}, err
	}
	return toTaskDef(doc), nil
}

// UpdateTaskDef updates an existing task definition.
func (s *GrowthStore) UpdateTaskDef(ctx context.Context, in api.UpdateTaskDefInput) (api.TaskDef, error) {
	taskID := strings.TrimSpace(in.TaskID)
	if taskID == "" {
		return api.TaskDef{}, api.ErrTaskNotFound
	}
	col, err := s.colPrimary(colTaskDefs)
	if err != nil {
		return api.TaskDef{}, err
	}
	var existing taskDefDoc
	if err := col.FindOne(ctx, bson.M{"taskId": taskID}).Decode(&existing); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.TaskDef{}, api.ErrTaskNotFound
		}
		return api.TaskDef{}, err
	}

	title := existing.Title
	if in.Title != nil {
		title = *in.Title
	}
	desc := existing.Description
	if in.Description != nil {
		desc = *in.Description
	}
	actionKey := existing.ActionKey
	if in.ActionKey != nil {
		actionKey = *in.ActionKey
	}
	targetCount := existing.TargetCount
	if in.TargetCount != nil {
		targetCount = *in.TargetCount
	}
	expReward := existing.ExpReward
	if in.ExpReward != nil {
		expReward = *in.ExpReward
	}
	coinReward := existing.CoinReward
	if in.CoinReward != nil {
		coinReward = *in.CoinReward
	}
	active := existing.Active
	if in.Active != nil {
		active = *in.Active
	}

	_, title, desc, actionKey, err = validateTaskDefFields(existing.Kind, title, desc, actionKey, targetCount, expReward, coinReward)
	if err != nil {
		return api.TaskDef{}, err
	}
	now := s.nowMilli(in.Now)
	var updated taskDefDoc
	err = col.FindOneAndUpdate(
		ctx,
		bson.M{"taskId": taskID},
		bson.M{"$set": bson.M{
			"title":       title,
			"description": desc,
			"actionKey":   actionKey,
			"targetCount": targetCount,
			"expReward":   expReward,
			"coinReward":  coinReward,
			"active":      active,
			"updatedAt":   now,
		}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.TaskDef{}, api.ErrTaskNotFound
	}
	if err != nil {
		return api.TaskDef{}, err
	}
	return toTaskDef(updated), nil
}

// DeleteTaskDef deletes a task definition by ID.
func (s *GrowthStore) DeleteTaskDef(ctx context.Context, taskID string) error {
	id := strings.TrimSpace(taskID)
	if id == "" {
		return api.ErrTaskNotFound
	}
	col, err := s.colPrimary(colTaskDefs)
	if err != nil {
		return err
	}
	res, err := col.DeleteOne(ctx, bson.M{"taskId": id})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return api.ErrTaskNotFound
	}
	return nil
}

// ListMyTasks merges active novice and daily task definitions with the user's progress.
func (s *GrowthStore) ListMyTasks(ctx context.Context, accountID string, kind string, now int64) ([]api.TaskProgressView, error) {
	now = s.nowMilli(now)
	defs, err := s.ListTaskDefs(ctx, kind, true)
	if err != nil {
		return nil, err
	}
	if len(defs) == 0 {
		return []api.TaskProgressView{}, nil
	}
	progCol, err := s.colPrimary(colTaskProgress)
	if err != nil {
		return nil, err
	}
	today := ledger.UTCDateString(now)
	cur, err := progCol.Find(ctx, bson.M{
		"accountId": accountID,
		"periodKey": bson.M{"$in": []string{api.TaskPeriodLifetime, today}},
	})
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close errors cannot alter already decoded task progress rows.
		_ = cur.Close(ctx)
	}()
	byKey := map[[2]string]taskProgressDoc{}
	for cur.Next(ctx) {
		var p taskProgressDoc
		if decErr := cur.Decode(&p); decErr != nil {
			return nil, decErr
		}
		byKey[[2]string{p.TaskID, p.PeriodKey}] = p
	}
	if err := cur.Err(); err != nil {
		return nil, err
	}
	out := make([]api.TaskProgressView, 0, len(defs))
	for _, def := range defs {
		period := taskPeriodKey(def.Kind, now)
		p := byKey[[2]string{def.TaskID, period}]
		out = append(out, api.TaskProgressView{
			Task:        def,
			PeriodKey:   period,
			Progress:    p.Progress,
			Completed:   p.Completed,
			CompletedAt: p.CompletedAt,
			Claimed:     p.Claimed,
			ClaimedAt:   p.ClaimedAt,
		})
	}
	return out, nil
}

// RecordTaskProgress advances active tasks matching actionKey (or explicit taskID) for the user.
func (s *GrowthStore) RecordTaskProgress(ctx context.Context, in api.RecordTaskProgressInput) ([]api.TaskProgressView, error) {
	delta := in.Delta
	if delta <= 0 {
		delta = 1
	}
	if delta > 1000 {
		return nil, api.ErrInvalidInput
	}
	actionKey := api.NormalizeSlug(in.ActionKey)
	taskID := strings.TrimSpace(in.TaskID)
	if actionKey == "" && taskID == "" {
		return nil, api.ErrInvalidInput
	}
	now := s.nowMilli(in.Now)

	defCol, err := s.colRead(colTaskDefs)
	if err != nil {
		return nil, err
	}
	progCol, err := s.colPrimary(colTaskProgress)
	if err != nil {
		return nil, err
	}
	filter := bson.M{"active": true}
	if taskID != "" {
		filter["taskId"] = taskID
	} else {
		filter["actionKey"] = actionKey
	}
	cur, err := defCol.Find(ctx, filter)
	if err != nil {
		return nil, err
	}
	var defs []api.TaskDef
	for cur.Next(ctx) {
		var d taskDefDoc
		if decErr := cur.Decode(&d); decErr != nil {
			// Close cursor before returning decode failure when listing matching tasks.
			_ = cur.Close(ctx)
			return nil, decErr
		}
		defs = append(defs, toTaskDef(d))
	}
	curErr := cur.Err()
	// Cursor fully drained; close error cannot alter matched task definitions.
	_ = cur.Close(ctx)
	if curErr != nil {
		return nil, curErr
	}
	if len(defs) == 0 {
		if taskID != "" {
			return nil, api.ErrTaskNotFound
		}
		return []api.TaskProgressView{}, nil
	}

	out := make([]api.TaskProgressView, 0, len(defs))
	for _, def := range defs {
		period := taskPeriodKey(def.Kind, now)
		var view api.TaskProgressView
		txErr := s.withTxRetry(ctx, func(txCtx context.Context) error {
			var existing taskProgressDoc
			findErr := progCol.FindOne(txCtx, bson.M{
				"accountId": in.AccountID,
				"taskId":    def.TaskID,
				"periodKey": period,
			}).Decode(&existing)
			switch {
			case findErr == nil:
				newProg := min(existing.Progress+delta, def.TargetCount)
				completed := existing.Completed || newProg >= def.TargetCount
				completedAt := existing.CompletedAt
				if completed && completedAt == 0 {
					completedAt = now
				}
				if _, upErr := progCol.UpdateOne(
					txCtx,
					bson.M{"accountId": in.AccountID, "taskId": def.TaskID, "periodKey": period},
					bson.M{"$set": bson.M{
						"progress":    newProg,
						"targetCount": def.TargetCount,
						"completed":   completed,
						"completedAt": completedAt,
						"updatedAt":   now,
					}},
				); upErr != nil {
					return upErr
				}
				view = api.TaskProgressView{
					Task:        def,
					PeriodKey:   period,
					Progress:    newProg,
					Completed:   completed,
					CompletedAt: completedAt,
					Claimed:     existing.Claimed,
					ClaimedAt:   existing.ClaimedAt,
				}
				return nil

			case errors.Is(findErr, mongo.ErrNoDocuments):
				newProg := min(delta, def.TargetCount)
				completed := newProg >= def.TargetCount
				var completedAt int64
				if completed {
					completedAt = now
				}
				doc := taskProgressDoc{
					AccountID:   in.AccountID,
					TaskID:      def.TaskID,
					PeriodKey:   period,
					Progress:    newProg,
					TargetCount: def.TargetCount,
					Completed:   completed,
					CompletedAt: completedAt,
					Claimed:     false,
					UpdatedAt:   now,
				}
				if _, insErr := progCol.InsertOne(txCtx, doc); insErr != nil {
					return insErr
				}
				view = api.TaskProgressView{
					Task:        def,
					PeriodKey:   period,
					Progress:    newProg,
					Completed:   completed,
					CompletedAt: completedAt,
					Claimed:     false,
				}
				return nil

			default:
				return findErr
			}
		})
		if txErr != nil {
			return nil, txErr
		}
		out = append(out, view)
	}
	return out, nil
}

// ClaimTaskReward atomically transitions a completed task from claimed=false to claimed=true
// (preventing concurrent double-claim) and settles EXP and coin rewards inside one transaction.
func (s *GrowthStore) ClaimTaskReward(ctx context.Context, accountID string, uid int64, taskID string, now int64) (api.ClaimTaskOutcome, error) {
	id := strings.TrimSpace(taskID)
	if id == "" {
		return api.ClaimTaskOutcome{}, api.ErrTaskNotFound
	}
	now = s.nowMilli(now)
	cfg := s.settings(ctx)

	var out api.ClaimTaskOutcome
	err := s.withTxRetry(ctx, func(txCtx context.Context) error {
		out = api.ClaimTaskOutcome{}
		defCol, colErr := s.colPrimary(colTaskDefs)
		if colErr != nil {
			return colErr
		}
		progCol, colErr := s.colPrimary(colTaskProgress)
		if colErr != nil {
			return colErr
		}
		acctCol, colErr := s.colPrimary(colAccounts)
		if colErr != nil {
			return colErr
		}
		coinCol, colErr := s.colPrimary(colCoinAccounts)
		if colErr != nil {
			return colErr
		}

		var defDoc taskDefDoc
		if defErr := defCol.FindOne(txCtx, bson.M{"taskId": id, "active": true}).Decode(&defDoc); defErr != nil {
			if errors.Is(defErr, mongo.ErrNoDocuments) {
				return api.ErrTaskNotFound
			}
			return defErr
		}
		period := taskPeriodKey(defDoc.Kind, now)

		// Atomic CAS transition: completed=true && claimed=false -> claimed=true.
		var claimedDoc taskProgressDoc
		casErr := progCol.FindOneAndUpdate(
			txCtx,
			bson.M{
				"accountId": accountID,
				"taskId":    id,
				"periodKey": period,
				"completed": true,
				"claimed":   false,
			},
			bson.M{
				"$set": bson.M{
					"claimed":   true,
					"claimedAt": now,
					"updatedAt": now,
				},
			},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&claimedDoc)
		if errors.Is(casErr, mongo.ErrNoDocuments) {
			var existing taskProgressDoc
			checkErr := progCol.FindOne(txCtx, bson.M{"accountId": accountID, "taskId": id, "periodKey": period}).Decode(&existing)
			if checkErr == nil && existing.Claimed {
				return api.ErrTaskAlreadyClaimed
			}
			if checkErr != nil && !errors.Is(checkErr, mongo.ErrNoDocuments) {
				return checkErr
			}
			return api.ErrTaskNotCompleted
		}
		if casErr != nil {
			return casErr
		}

		var (
			totalExp int64
			newLevel int
		)
		if defDoc.ExpReward > 0 {
			var expErr error
			_, newLevel, totalExp, _, expErr = s.applyExpDeltaInTx(
				txCtx,
				accountID,
				uid,
				api.ExpActionTaskReward,
				defDoc.ExpReward,
				ledger.UTCDateString(now),
				id+":"+period,
				"",
				cfg,
				now,
			)
			if expErr != nil {
				return expErr
			}
		} else {
			acctDoc, _, acctErr := s.loadAccountDoc(txCtx, acctCol, accountID)
			if acctErr != nil {
				return acctErr
			}
			totalExp = acctDoc.TotalExp
			newLevel = ledger.ComputeLevel(acctDoc.TotalExp, cfg.LevelThresholds)
		}

		var coinBalance int64
		if defDoc.CoinReward > 0 {
			credRes, credErr := s.creditCoinsInTx(txCtx, api.CoinTransferInput{
				AccountID:      accountID,
				Counterparty:   api.SystemTreasuryAcct,
				Amount:         defDoc.CoinReward,
				Reason:         api.CoinReasonTaskReward,
				RefKind:        "task",
				RefID:          id,
				IdempotencyKey: "task_claim:" + accountID + ":" + id + ":" + period,
				Now:            now,
			})
			if credErr != nil {
				return credErr
			}
			coinBalance = credRes.BalanceAfter
		} else {
			coinDoc, _, coinErr := s.loadCoinAccount(txCtx, coinCol, accountID)
			if coinErr != nil {
				return coinErr
			}
			coinBalance = coinDoc.Balance
		}

		out = api.ClaimTaskOutcome{
			TaskID:       id,
			PeriodKey:    period,
			ExpAwarded:   defDoc.ExpReward,
			CoinsAwarded: defDoc.CoinReward,
			TotalExp:     totalExp,
			Level:        newLevel,
			CoinBalance:  coinBalance,
		}
		return nil
	})
	if err != nil {
		return api.ClaimTaskOutcome{}, err
	}
	if out.ExpAwarded > 0 {
		s.invalidateLevel(accountID)
	}
	return out, nil
}
