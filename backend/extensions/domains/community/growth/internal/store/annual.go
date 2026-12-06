package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/internal/ledger"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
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
	findErr := reportCol.FindOne(ctx, bson.M{"accountId": accountID, "year": year}).Decode(&existing)
	if findErr == nil {
		return toAnnualReport(existing), false, nil
	}
	if !errors.Is(findErr, mongo.ErrNoDocuments) {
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
	expCur, err := expCol.Find(ctx, bson.M{
		"accountId": accountID,
		"createdAt": bson.M{"$gte": startMs, "$lt": endMs},
	})
	if err != nil {
		return api.AnnualReport{}, false, err
	}
	for expCur.Next(ctx) {
		var row expLedgerDoc
		if decErr := expCur.Decode(&row); decErr != nil {
			// Close cursor before returning EXP aggregation decode error.
			_ = expCur.Close(ctx)
			return api.AnnualReport{}, false, decErr
		}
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
	expCurErr := expCur.Err()
	// Cursor fully drained; close error cannot alter summed yearly EXP.
	_ = expCur.Close(ctx)
	if expCurErr != nil {
		return api.AnnualReport{}, false, expCurErr
	}

	// 2. Check-ins in year & longest streak within that year.
	chkCur, err := chkCol.Find(ctx, bson.M{
		"accountId": accountID,
		"dayKey":    bson.M{"$gte": yearPrefix + "01-01", "$lte": yearPrefix + "12-31"},
	})
	if err != nil {
		return api.AnnualReport{}, false, err
	}
	var yearDays []string
	for chkCur.Next(ctx) {
		var row checkinDoc
		if decErr := chkCur.Decode(&row); decErr != nil {
			// Close cursor before returning check-in aggregation decode error.
			_ = chkCur.Close(ctx)
			return api.AnnualReport{}, false, decErr
		}
		yearDays = append(yearDays, row.DayKey)
	}
	chkCurErr := chkCur.Err()
	// Cursor fully drained; close error cannot alter collected check-in days.
	_ = chkCur.Close(ctx)
	if chkCurErr != nil {
		return api.AnnualReport{}, false, chkCurErr
	}
	checkinDays := len(yearDays)
	_, longestStreak := ledger.ComputeStreaks(yearDays, fmt.Sprintf("%04d-12-31", year))

	// 3. Coins earned and spent in year from unified double-entry journal.
	var coinsEarned, coinsSpent int64
	coinCur, err := coinCol.Find(ctx, bson.M{
		"accountId": accountID,
		"createdAt": bson.M{"$gte": startMs, "$lt": endMs},
	})
	if err != nil {
		return api.AnnualReport{}, false, err
	}
	for coinCur.Next(ctx) {
		var row coinJournalDoc
		if decErr := coinCur.Decode(&row); decErr != nil {
			// Close cursor before returning coin journal aggregation decode error.
			_ = coinCur.Close(ctx)
			return api.AnnualReport{}, false, decErr
		}
		switch row.Direction {
		case api.CoinDirectionCredit:
			coinsEarned += row.Amount
		case api.CoinDirectionDebit:
			coinsSpent += row.Amount
		}
	}
	coinCurErr := coinCur.Err()
	// Cursor fully drained; close error cannot alter summed coin totals.
	_ = coinCur.Close(ctx)
	if coinCurErr != nil {
		return api.AnnualReport{}, false, coinCurErr
	}

	// 4. Fanclubs joined through end of year.
	fcCount, err := memCol.CountDocuments(ctx, bson.M{
		"memberAccountId": accountID,
		"joinedAt":        bson.M{"$lt": endMs},
	})
	if err != nil {
		return api.AnnualReport{}, false, err
	}

	// 5. Quizzes passed in year.
	quizCur, err := quizCol.Find(ctx, bson.M{
		"accountId":   accountID,
		"passed":      true,
		"submittedAt": bson.M{"$gte": startMs, "$lt": endMs},
	})
	if err != nil {
		return api.AnnualReport{}, false, err
	}
	var quizzesPassed int
	for quizCur.Next(ctx) {
		var row quizSessionDoc
		if decErr := quizCur.Decode(&row); decErr != nil {
			// Close cursor before returning quiz aggregation decode error.
			_ = quizCur.Close(ctx)
			return api.AnnualReport{}, false, decErr
		}
		quizzesPassed++
		if row.Category != "" {
			candidateTags = append(candidateTags, row.Category)
		}
	}
	quizCurErr := quizCur.Err()
	// Cursor fully drained; close error cannot alter passed quiz count.
	_ = quizCur.Close(ctx)
	if quizCurErr != nil {
		return api.AnnualReport{}, false, quizCurErr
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
	if _, insErr := reportCol.InsertOne(ctx, doc); insErr != nil {
		if mongo.IsDuplicateKeyError(insErr) {
			var winner annualReportDoc
			if err := reportCol.FindOne(ctx, bson.M{"accountId": accountID, "year": year}).Decode(&winner); err != nil {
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
	filter := bson.M{}
	if strings.TrimSpace(afterAccountID) != "" {
		filter["_id"] = bson.M{"$gt": afterAccountID}
	}
	cur, err := acctCol.Find(
		ctx,
		filter,
		options.Find().
			SetProjection(bson.M{"accountId": 1, "uid": 1}).
			SetSort(bson.D{{Key: "_id", Value: 1}}).
			SetLimit(int64(limit)),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close errors cannot alter already decoded candidate account IDs.
		_ = cur.Close(ctx)
	}()
	var out []struct {
		AccountID string
		UID       int64
	}
	for cur.Next(ctx) {
		var row struct {
			AccountID string `bson:"accountId"`
			UID       int64  `bson:"uid"`
		}
		if decErr := cur.Decode(&row); decErr != nil {
			return nil, decErr
		}
		if row.AccountID != "" {
			out = append(out, struct {
				AccountID string
				UID       int64
			}{AccountID: row.AccountID, UID: row.UID})
		}
	}
	if err := cur.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
