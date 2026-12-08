package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/internal/ledger"
)

func yearBoundsUTC(year int) (startMs, endMs int64, yearPrefix string) {
	start := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(year+1, time.January, 1, 0, 0, 0, 0, time.UTC)
	return start.UnixMilli(), end.UnixMilli(), fmt.Sprintf("%04d-", year)
}

// GetOrGenerateAnnualReport returns the persisted immutable annual report snapshot
// for (accountID, year), computing and storing it on-demand if missing.
func (s *GrowthStore) GetOrGenerateAnnualReport(ctx context.Context, accountID string, uid int64, year int, now int64) (api.AnnualReport, error) {
	report, _, err := s.GenerateAnnualReportSnapshot(ctx, accountID, uid, year, now)
	return report, err
}

// GenerateAnnualReportSnapshot ensures an immutable annual footprint snapshot exists
// for (accountID, year). Returns (report, created, err).
func (s *GrowthStore) GenerateAnnualReportSnapshot(ctx context.Context, accountID string, uid int64, year int, now int64) (api.AnnualReport, bool, error) {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return api.AnnualReport{}, false, api.ErrInvalidInput
	}
	if year < api.MinAnnualReportYear || year > api.MaxAnnualReportYear {
		return api.AnnualReport{}, false, api.ErrInvalidYear
	}

	reportCol, err := s.colPrimary(colAnnualReports)
	if err != nil {
		return api.AnnualReport{}, false, err
	}
	var existing annualReportDoc
	findErr := reportCol.FindOne(ctx, datastore.And(
		datastore.Eq("accountId", accountID),
		datastore.Eq("year", year),
	), datastore.FindOneOptions{}, &existing)
	if findErr == nil {
		return toAnnualReport(existing), false, nil
	}
	if !errors.Is(findErr, datastore.ErrNotFound) {
		return api.AnnualReport{}, false, findErr
	}

	now = s.nowMilli(now)
	startMs, endMs, yearPrefix := yearBoundsUTC(year)
	cfg := s.settings(ctx)

	acctCol, err := s.colRead(colAccounts)
	if err != nil {
		return api.AnnualReport{}, false, err
	}
	expCol, err := s.colRead(colExpLedger)
	if err != nil {
		return api.AnnualReport{}, false, err
	}
	chkCol, err := s.colRead(colCheckins)
	if err != nil {
		return api.AnnualReport{}, false, err
	}
	coinCol, err := s.colRead(colCoinJournal)
	if err != nil {
		return api.AnnualReport{}, false, err
	}
	memCol, err := s.colRead(colFanclubMembers)
	if err != nil {
		return api.AnnualReport{}, false, err
	}
	quizCol, err := s.colRead(colQuizSessions)
	if err != nil {
		return api.AnnualReport{}, false, err
	}

	acctDoc, _, err := s.loadAccountDoc(ctx, acctCol, accountID)
	if err != nil {
		return api.AnnualReport{}, false, err
	}
	outUID := acctDoc.UID
	if outUID == 0 {
		outUID = uid
	}
	levelReached := ledger.ComputeLevel(acctDoc.TotalExp, cfg.LevelThresholds)
	candidateTags := append([]string{}, acctDoc.UnlockedPartitions...)

	// 1. EXP earned in year.
	var totalExpEarned int64
	var expRows []expLedgerDoc
	if err := expCol.Find(ctx, datastore.And(
		datastore.Eq("accountId", accountID),
		datastore.Gte("createdAt", startMs),
		datastore.Lt("createdAt", endMs),
	), datastore.FindOptions{}, &expRows); err != nil {
		return api.AnnualReport{}, false, err
	}
	for _, row := range expRows {
		if row.Amount > 0 {
			totalExpEarned += row.Amount
		}
		if row.LevelAfter > levelReached {
			levelReached = row.LevelAfter
		}
		if row.Action != "" && row.Action != api.ExpActionAdminAdjust {
			candidateTags = append(candidateTags, row.Action)
		}
	}

	// 2. Check-ins in year & longest streak within that year.
	var chkRows []checkinDoc
	if err := chkCol.Find(ctx, datastore.And(
		datastore.Eq("accountId", accountID),
		datastore.Gte("dayKey", yearPrefix+"01-01"),
		datastore.Lte("dayKey", yearPrefix+"12-31"),
	), datastore.FindOptions{}, &chkRows); err != nil {
		return api.AnnualReport{}, false, err
	}
	yearDays := make([]string, 0, len(chkRows))
	for _, row := range chkRows {
		yearDays = append(yearDays, row.DayKey)
	}
	checkinDays := len(yearDays)
	_, longestStreak := ledger.ComputeStreaks(yearDays, fmt.Sprintf("%04d-12-31", year))

	// 3. Coins earned and spent in year from unified double-entry journal.
	var coinsEarned, coinsSpent int64
	var coinRows []coinJournalDoc
	if err := coinCol.Find(ctx, datastore.And(
		datastore.Eq("accountId", accountID),
		datastore.Gte("createdAt", startMs),
		datastore.Lt("createdAt", endMs),
	), datastore.FindOptions{}, &coinRows); err != nil {
		return api.AnnualReport{}, false, err
	}
	for _, row := range coinRows {
		switch row.Direction {
		case api.CoinDirectionCredit:
			coinsEarned += row.Amount
		case api.CoinDirectionDebit:
			coinsSpent += row.Amount
		}
	}

	// 4. Fanclubs joined through end of year.
	fcCount, err := memCol.Count(ctx, datastore.And(
		datastore.Eq("memberAccountId", accountID),
		datastore.Lt("joinedAt", endMs),
	))
	if err != nil {
		return api.AnnualReport{}, false, err
	}

	// 5. Quizzes passed in year.
	var quizRows []quizSessionDoc
	if err := quizCol.Find(ctx, datastore.And(
		datastore.Eq("accountId", accountID),
		datastore.Eq("passed", true),
		datastore.Gte("submittedAt", startMs),
		datastore.Lt("submittedAt", endMs),
	), datastore.FindOptions{}, &quizRows); err != nil {
		return api.AnnualReport{}, false, err
	}
	var quizzesPassed int
	for _, row := range quizRows {
		quizzesPassed++
		if row.Category != "" {
			candidateTags = append(candidateTags, row.Category)
		}
	}

	topTags, highlights := ledger.SynthesizeAnnualFootprint(
		levelReached, checkinDays, longestStreak, coinsEarned, coinsSpent, int(fcCount), quizzesPassed, candidateTags,
	)

	doc := annualReportDoc{
		AccountID:      accountID,
		UID:            outUID,
		Year:           year,
		TotalExpEarned: totalExpEarned,
		LevelReached:   levelReached,
		CheckinDays:    checkinDays,
		LongestStreak:  longestStreak,
		CoinsEarned:    coinsEarned,
		CoinsSpent:     coinsSpent,
		FanclubsJoined: int(fcCount),
		QuizzesPassed:  quizzesPassed,
		TopTags:        topTags,
		Highlights:     highlights,
		GeneratedAt:    now,
	}
	if insErr := reportCol.InsertOne(ctx, doc); insErr != nil {
		if errors.Is(insErr, datastore.ErrDuplicateKey) {
			var winner annualReportDoc
			if err := reportCol.FindOne(ctx, datastore.And(
				datastore.Eq("accountId", accountID),
				datastore.Eq("year", year),
			), datastore.FindOneOptions{}, &winner); err != nil {
				return api.AnnualReport{}, false, err
			}
			return toAnnualReport(winner), false, nil
		}
		return api.AnnualReport{}, false, insErr
	}
	return toAnnualReport(doc), true, nil
}

// ListAnnualReportCandidateAccounts pages through growth accounts in stable accountId order for batch generation.
func (s *GrowthStore) ListAnnualReportCandidateAccounts(ctx context.Context, afterAccountID string, limit int) ([]struct {
	AccountID string
	UID       int64
}, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	acctCol, err := s.colRead(colAccounts)
	if err != nil {
		return nil, err
	}
	filter := datastore.All()
	if strings.TrimSpace(afterAccountID) != "" {
		filter = datastore.Gt("_id", afterAccountID)
	}
	var rows []struct {
		AccountID string `store:"accountId"`
		UID       int64  `store:"uid"`
	}
	if err := acctCol.Find(
		ctx,
		filter,
		datastore.FindOptions{
			Projection: []string{"accountId", "uid"},
			Sort:       []datastore.SortField{datastore.Asc("_id")},
			Limit:      int64(limit),
		},
		&rows,
	); err != nil {
		return nil, err
	}
	var out []struct {
		AccountID string
		UID       int64
	}
	for _, row := range rows {
		if row.AccountID != "" {
			out = append(out, struct {
				AccountID string
				UID       int64
			}{AccountID: row.AccountID, UID: row.UID})
		}
	}
	return out, nil
}
