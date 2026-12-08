package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/internal/ledger"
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
	var expDocs []expLedgerDoc
	if err := expCol.Find(ctx, datastore.Eq("accountId", accountID), datastore.FindOptions{
		Sort: []datastore.SortField{datastore.Desc("createdAt")},
	}, &expDocs); err != nil {
		return api.ExportBundle{}, err
	}
	for _, d := range expDocs {
		bundle.ExpLedger = append(bundle.ExpLedger, toExpLedgerEntry(d))
	}

	quizCol, err := s.colRead(colQuizSessions)
	if err != nil {
		return api.ExportBundle{}, err
	}
	var quizDocs []quizSessionDoc
	if err := quizCol.Find(ctx, datastore.Eq("accountId", accountID), datastore.FindOptions{
		Sort: []datastore.SortField{datastore.Desc("startedAt")},
	}, &quizDocs); err != nil {
		return api.ExportBundle{}, err
	}
	for _, d := range quizDocs {
		bundle.QuizSessions = append(bundle.QuizSessions, toQuizSession(d))
	}

	chkCol, err := s.colRead(colCheckins)
	if err != nil {
		return api.ExportBundle{}, err
	}
	var chkDocs []checkinDoc
	if err := chkCol.Find(ctx, datastore.Eq("accountId", accountID), datastore.FindOptions{
		Sort: []datastore.SortField{datastore.Desc("dayKey")},
	}, &chkDocs); err != nil {
		return api.ExportBundle{}, err
	}
	for _, d := range chkDocs {
		bundle.Checkins = append(bundle.Checkins, toCheckinRecord(d))
	}

	progCol, err := s.colRead(colTaskProgress)
	if err != nil {
		return api.ExportBundle{}, err
	}
	var progDocs []taskProgressDoc
	if err := progCol.Find(ctx, datastore.Eq("accountId", accountID), datastore.FindOptions{
		Sort: []datastore.SortField{datastore.Desc("updatedAt")},
	}, &progDocs); err != nil {
		return api.ExportBundle{}, err
	}
	for _, p := range progDocs {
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
	var journalDocs []coinJournalDoc
	if err := journalCol.Find(ctx, datastore.Eq("accountId", accountID), datastore.FindOptions{
		Sort: []datastore.SortField{datastore.Desc("createdAt")},
	}, &journalDocs); err != nil {
		return api.ExportBundle{}, err
	}
	for _, d := range journalDocs {
		bundle.CoinJournal = append(bundle.CoinJournal, toCoinJournalEntry(d))
	}

	clubCol, err := s.colRead(colFanclubs)
	if err != nil {
		return api.ExportBundle{}, err
	}
	var ownedClub fanclubDoc
	if clubErr := clubCol.FindOne(ctx, datastore.Eq("_id", accountID), datastore.FindOneOptions{}, &ownedClub); clubErr == nil {
		c := toFanclub(ownedClub)
		bundle.OwnedFanclub = &c
	} else if !errors.Is(clubErr, datastore.ErrNotFound) {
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
	var repDocs []annualReportDoc
	if err := repCol.Find(ctx, datastore.Eq("accountId", accountID), datastore.FindOptions{
		Sort: []datastore.SortField{datastore.Desc("year")},
	}, &repDocs); err != nil {
		return api.ExportBundle{}, err
	}
	for _, d := range repDocs {
		bundle.AnnualReports = append(bundle.AnnualReports, toAnnualReport(d))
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
		var memRows []struct {
			CreatorAccountID string `store:"creatorAccountId"`
		}
		if findErr := memCol.Find(
			txCtx,
			datastore.Eq("memberAccountId", accountID),
			datastore.FindOptions{Projection: []string{"creatorAccountId"}},
			&memRows,
		); findErr != nil {
			return findErr
		}
		for _, row := range memRows {
			if row.CreatorAccountID == "" {
				continue
			}
			if _, upErr := clubCol.UpdateOne(
				txCtx,
				datastore.And(
					datastore.Eq("_id", row.CreatorAccountID),
					datastore.Gt("memberCount", int64(0)),
				),
				datastore.NewMutation().
					Inc("memberCount", int64(-1)).
					Set("updatedAt", now),
				false,
			); upErr != nil {
				return upErr
			}
		}

		// Remove memberships held by this user and any fanclub owned by this user.
		if _, delErr := memCol.DeleteMany(txCtx, datastore.Or(
			datastore.Eq("memberAccountId", accountID),
			datastore.Eq("creatorAccountId", accountID),
		)); delErr != nil {
			return delErr
		}
		if _, delErr := clubCol.DeleteOne(txCtx, datastore.Eq("_id", accountID)); delErr != nil {
			return delErr
		}
		if _, delErr := acctCol.DeleteOne(txCtx, datastore.Eq("_id", accountID)); delErr != nil {
			return delErr
		}
		if _, delErr := expCol.DeleteMany(txCtx, datastore.Eq("accountId", accountID)); delErr != nil {
			return delErr
		}
		if _, delErr := dailyCol.DeleteMany(txCtx, datastore.Eq("accountId", accountID)); delErr != nil {
			return delErr
		}
		if _, delErr := quizCol.DeleteMany(txCtx, datastore.Eq("accountId", accountID)); delErr != nil {
			return delErr
		}
		if _, delErr := chkCol.DeleteMany(txCtx, datastore.Eq("accountId", accountID)); delErr != nil {
			return delErr
		}
		if _, delErr := progCol.DeleteMany(txCtx, datastore.Eq("accountId", accountID)); delErr != nil {
			return delErr
		}
		if _, delErr := coinAcctCol.DeleteOne(txCtx, datastore.Eq("_id", accountID)); delErr != nil {
			return delErr
		}
		if _, delErr := journalCol.DeleteMany(txCtx, datastore.Eq("accountId", accountID)); delErr != nil {
			return delErr
		}
		if _, delErr := repCol.DeleteMany(txCtx, datastore.Eq("accountId", accountID)); delErr != nil {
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
