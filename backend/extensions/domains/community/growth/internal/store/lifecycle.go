package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/internal/ledger"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// ExportAccountData collects all personal growth records for dataexport.sources@1.
func (s *GrowthStore) ExportAccountData(ctx context.Context, accountID string) (api.ExportBundle, error) {
	now := s.nowMilli(0)
	bundle := api.ExportBundle{
		ExpLedger:     []api.ExpLedgerEntry{},
		QuizSessions:  []api.QuizSession{},
		Checkins:      []api.CheckinRecord{},
		TaskProgress:  []api.TaskProgressView{},
		CoinJournal:   []api.CoinJournalEntry{},
		JoinedClubs:   []api.FanclubMember{},
		AnnualReports: []api.AnnualReport{},
	}

	acctCol, err := s.colRead(colAccounts)
	if err != nil {
		return api.ExportBundle{}, err
	}
	acctDoc, foundAcct, err := s.loadAccountDoc(ctx, acctCol, accountID)
	if err != nil {
		return api.ExportBundle{}, err
	}
	if foundAcct {
		acctView, acctErr := s.GetAccount(ctx, accountID, acctDoc.UID, now)
		if acctErr != nil {
			return api.ExportBundle{}, acctErr
		}
		bundle.Account = &acctView
	}

	expCol, err := s.colRead(colExpLedger)
	if err != nil {
		return api.ExportBundle{}, err
	}
	expCur, err := expCol.Find(ctx, bson.M{"accountId": accountID}, options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}))
	if err != nil {
		return api.ExportBundle{}, err
	}
	for expCur.Next(ctx) {
		var d expLedgerDoc
		if decErr := expCur.Decode(&d); decErr != nil {
			// Close cursor before returning EXP export decode error.
			_ = expCur.Close(ctx)
			return api.ExportBundle{}, decErr
		}
		bundle.ExpLedger = append(bundle.ExpLedger, toExpLedgerEntry(d))
	}
	expCurErr := expCur.Err()
	// Cursor drained; close error cannot alter exported EXP ledger rows.
	_ = expCur.Close(ctx)
	if expCurErr != nil {
		return api.ExportBundle{}, expCurErr
	}

	quizCol, err := s.colRead(colQuizSessions)
	if err != nil {
		return api.ExportBundle{}, err
	}
	quizCur, err := quizCol.Find(ctx, bson.M{"accountId": accountID}, options.Find().SetSort(bson.D{{Key: "startedAt", Value: -1}}))
	if err != nil {
		return api.ExportBundle{}, err
	}
	for quizCur.Next(ctx) {
		var d quizSessionDoc
		if decErr := quizCur.Decode(&d); decErr != nil {
			// Close cursor before returning quiz export decode error.
			_ = quizCur.Close(ctx)
			return api.ExportBundle{}, decErr
		}
		bundle.QuizSessions = append(bundle.QuizSessions, toQuizSession(d))
	}
	quizCurErr := quizCur.Err()
	// Cursor drained; close error cannot alter exported quiz sessions.
	_ = quizCur.Close(ctx)
	if quizCurErr != nil {
		return api.ExportBundle{}, quizCurErr
	}

	chkCol, err := s.colRead(colCheckins)
	if err != nil {
		return api.ExportBundle{}, err
	}
	chkCur, err := chkCol.Find(ctx, bson.M{"accountId": accountID}, options.Find().SetSort(bson.D{{Key: "dayKey", Value: -1}}))
	if err != nil {
		return api.ExportBundle{}, err
	}
	for chkCur.Next(ctx) {
		var d checkinDoc
		if decErr := chkCur.Decode(&d); decErr != nil {
			// Close cursor before returning check-in export decode error.
			_ = chkCur.Close(ctx)
			return api.ExportBundle{}, decErr
		}
		bundle.Checkins = append(bundle.Checkins, toCheckinRecord(d))
	}
	chkCurErr := chkCur.Err()
	// Cursor drained; close error cannot alter exported check-in rows.
	_ = chkCur.Close(ctx)
	if chkCurErr != nil {
		return api.ExportBundle{}, chkCurErr
	}

	progCol, err := s.colRead(colTaskProgress)
	if err != nil {
		return api.ExportBundle{}, err
	}
	progCur, err := progCol.Find(ctx, bson.M{"accountId": accountID}, options.Find().SetSort(bson.D{{Key: "updatedAt", Value: -1}}))
	if err != nil {
		return api.ExportBundle{}, err
	}
	for progCur.Next(ctx) {
		var p taskProgressDoc
		if decErr := progCur.Decode(&p); decErr != nil {
			// Close cursor before returning task progress export decode error.
			_ = progCur.Close(ctx)
			return api.ExportBundle{}, decErr
		}
		bundle.TaskProgress = append(bundle.TaskProgress, api.TaskProgressView{
			Task:        api.TaskDef{TaskID: p.TaskID, TargetCount: p.TargetCount},
			PeriodKey:   p.PeriodKey,
			Progress:    p.Progress,
			Completed:   p.Completed,
			CompletedAt: p.CompletedAt,
			Claimed:     p.Claimed,
			ClaimedAt:   p.ClaimedAt,
		})
	}
	progCurErr := progCur.Err()
	// Cursor drained; close error cannot alter exported task progress rows.
	_ = progCur.Close(ctx)
	if progCurErr != nil {
		return api.ExportBundle{}, progCurErr
	}

	coinAcctCol, err := s.colRead(colCoinAccounts)
	if err != nil {
		return api.ExportBundle{}, err
	}
	coinDoc, foundCoin, err := s.loadCoinAccount(ctx, coinAcctCol, accountID)
	if err != nil {
		return api.ExportBundle{}, err
	}
	if foundCoin {
		bal := toCoinBalance(coinDoc)
		bundle.CoinBalance = &bal
	}

	journalCol, err := s.colRead(colCoinJournal)
	if err != nil {
		return api.ExportBundle{}, err
	}
	jCur, err := journalCol.Find(ctx, bson.M{"accountId": accountID}, options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}))
	if err != nil {
		return api.ExportBundle{}, err
	}
	for jCur.Next(ctx) {
		var d coinJournalDoc
		if decErr := jCur.Decode(&d); decErr != nil {
			// Close cursor before returning coin journal export decode error.
			_ = jCur.Close(ctx)
			return api.ExportBundle{}, decErr
		}
		bundle.CoinJournal = append(bundle.CoinJournal, toCoinJournalEntry(d))
	}
	jCurErr := jCur.Err()
	// Cursor drained; close error cannot alter exported coin journal rows.
	_ = jCur.Close(ctx)
	if jCurErr != nil {
		return api.ExportBundle{}, jCurErr
	}

	clubCol, err := s.colRead(colFanclubs)
	if err != nil {
		return api.ExportBundle{}, err
	}
	var ownedClub fanclubDoc
	if clubErr := clubCol.FindOne(ctx, bson.M{"_id": accountID}).Decode(&ownedClub); clubErr == nil {
		c := toFanclub(ownedClub)
		bundle.OwnedFanclub = &c
	} else if !errors.Is(clubErr, mongo.ErrNoDocuments) {
		return api.ExportBundle{}, clubErr
	}

	joined, err := s.ListMyFanclubs(ctx, accountID, now)
	if err != nil {
		return api.ExportBundle{}, err
	}
	bundle.JoinedClubs = joined

	repCol, err := s.colRead(colAnnualReports)
	if err != nil {
		return api.ExportBundle{}, err
	}
	repCur, err := repCol.Find(ctx, bson.M{"accountId": accountID}, options.Find().SetSort(bson.D{{Key: "year", Value: -1}}))
	if err != nil {
		return api.ExportBundle{}, err
	}
	for repCur.Next(ctx) {
		var d annualReportDoc
		if decErr := repCur.Decode(&d); decErr != nil {
			// Close cursor before returning annual report export decode error.
			_ = repCur.Close(ctx)
			return api.ExportBundle{}, decErr
		}
		bundle.AnnualReports = append(bundle.AnnualReports, toAnnualReport(d))
	}
	repCurErr := repCur.Err()
	// Cursor drained; close error cannot alter exported annual reports.
	_ = repCur.Close(ctx)
	if repCurErr != nil {
		return api.ExportBundle{}, repCurErr
	}

	return bundle, nil
}

// CleanupAccountData removes personal growth records for accounts.cleanup@1 while
// decrementing affected fanclub member counts cleanly.
func (s *GrowthStore) CleanupAccountData(ctx context.Context, accountID string) error {
	now := s.nowMilli(0)
	err := s.withTx(ctx, func(txCtx context.Context) error {
		acctCol, colErr := s.colPrimary(colAccounts)
		if colErr != nil {
			return colErr
		}
		expCol, colErr := s.colPrimary(colExpLedger)
		if colErr != nil {
			return colErr
		}
		dailyCol, colErr := s.colPrimary(colDailyExp)
		if colErr != nil {
			return colErr
		}
		quizCol, colErr := s.colPrimary(colQuizSessions)
		if colErr != nil {
			return colErr
		}
		chkCol, colErr := s.colPrimary(colCheckins)
		if colErr != nil {
			return colErr
		}
		progCol, colErr := s.colPrimary(colTaskProgress)
		if colErr != nil {
			return colErr
		}
		coinAcctCol, colErr := s.colPrimary(colCoinAccounts)
		if colErr != nil {
			return colErr
		}
		journalCol, colErr := s.colPrimary(colCoinJournal)
		if colErr != nil {
			return colErr
		}
		clubCol, colErr := s.colPrimary(colFanclubs)
		if colErr != nil {
			return colErr
		}
		memCol, colErr := s.colPrimary(colFanclubMembers)
		if colErr != nil {
			return colErr
		}
		repCol, colErr := s.colPrimary(colAnnualReports)
		if colErr != nil {
			return colErr
		}

		// Decrement memberCount on every fanclub this user joined before removing memberships.
		cur, findErr := memCol.Find(
			txCtx,
			bson.M{"memberAccountId": accountID},
			options.Find().SetProjection(bson.M{"creatorAccountId": 1}),
		)
		if findErr != nil {
			return findErr
		}
		var joinedCreators []string
		for cur.Next(txCtx) {
			var row struct {
				CreatorAccountID string `bson:"creatorAccountId"`
			}
			if decErr := cur.Decode(&row); decErr != nil {
				// Close cursor before returning decode failure from cleanup transaction.
				_ = cur.Close(txCtx)
				return decErr
			}
			if row.CreatorAccountID != "" {
				joinedCreators = append(joinedCreators, row.CreatorAccountID)
			}
		}
		curErr := cur.Err()
		// Cursor drained; close error cannot alter collected fanclub creator IDs.
		_ = cur.Close(txCtx)
		if curErr != nil {
			return curErr
		}

		for _, creatorID := range joinedCreators {
			if _, upErr := clubCol.UpdateOne(
				txCtx,
				bson.M{"_id": creatorID, "memberCount": bson.M{"$gt": int64(0)}},
				bson.M{"$inc": bson.M{"memberCount": int64(-1)}, "$set": bson.M{"updatedAt": now}},
			); upErr != nil {
				return upErr
			}
		}

		// Remove memberships held by this user and any fanclub owned by this user.
		if _, delErr := memCol.DeleteMany(txCtx, bson.M{
			"$or": []bson.M{
				{"memberAccountId": accountID},
				{"creatorAccountId": accountID},
			},
		}); delErr != nil {
			return delErr
		}
		if _, delErr := clubCol.DeleteOne(txCtx, bson.M{"_id": accountID}); delErr != nil {
			return delErr
		}
		if _, delErr := acctCol.DeleteOne(txCtx, bson.M{"_id": accountID}); delErr != nil {
			return delErr
		}
		if _, delErr := expCol.DeleteMany(txCtx, bson.M{"accountId": accountID}); delErr != nil {
			return delErr
		}
		if _, delErr := dailyCol.DeleteMany(txCtx, bson.M{"accountId": accountID}); delErr != nil {
			return delErr
		}
		if _, delErr := quizCol.DeleteMany(txCtx, bson.M{"accountId": accountID}); delErr != nil {
			return delErr
		}
		if _, delErr := chkCol.DeleteMany(txCtx, bson.M{"accountId": accountID}); delErr != nil {
			return delErr
		}
		if _, delErr := progCol.DeleteMany(txCtx, bson.M{"accountId": accountID}); delErr != nil {
			return delErr
		}
		if _, delErr := coinAcctCol.DeleteOne(txCtx, bson.M{"_id": accountID}); delErr != nil {
			return delErr
		}
		if _, delErr := journalCol.DeleteMany(txCtx, bson.M{"accountId": accountID}); delErr != nil {
			return delErr
		}
		if _, delErr := repCol.DeleteMany(txCtx, bson.M{"accountId": accountID}); delErr != nil {
			return delErr
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.invalidateLevel(accountID)
	s.invalidateMedal(accountID)
	_ = ledger.UTCDateString(now)
	return nil
}
