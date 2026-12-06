package store

import (
	"context"
	"errors"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/internal/domain"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type rewardTierDoc struct {
	RankFrom  int    `bson:"rankFrom"`
	RankTo    int    `bson:"rankTo"`
	Coins     int64  `bson:"coins"`
	BadgeCode string `bson:"badgeCode"`
	Title     string `bson:"title"`
}

type contestDoc struct {
	ID                 string          `bson:"id"`
	Slug               string          `bson:"slug"`
	Title              string          `bson:"title"`
	Description        string          `bson:"description"`
	CoverURL           string          `bson:"coverUrl"`
	TagNames           []string        `bson:"tagNames"`
	Status             string          `bson:"status"`
	StartAt            int64           `bson:"startAt"`
	EndAt              int64           `bson:"endAt"`
	JudgeWeightPercent int             `bson:"judgeWeightPercent"`
	PrizePoolCoins     int64           `bson:"prizePoolCoins"`
	RewardTiers        []rewardTierDoc `bson:"rewardTiers"`
	EntryCount         int64           `bson:"entryCount"`
	CreatedAt          int64           `bson:"createdAt"`
	UpdatedAt          int64           `bson:"updatedAt"`
	UpdatedBy          string          `bson:"updatedBy"`
	SettledAt          int64           `bson:"settledAt"`
}

type contestEntryDoc struct {
	ID               string   `bson:"id"`
	ContestID        string   `bson:"contestId"`
	WorkType         string   `bson:"workType"`
	WorkRef          string   `bson:"workRef"`
	WorkTitle        string   `bson:"workTitle"`
	MatchedTags      []string `bson:"matchedTags"`
	AuthorAccountID  string   `bson:"authorAccountId"`
	AuthorUID        int64    `bson:"authorUid"`
	EnrollmentSource string   `bson:"enrollmentSource"`
	PopularityScore  float64  `bson:"popularityScore"`
	JudgeScore       float64  `bson:"judgeScore"`
	FinalScore       float64  `bson:"finalScore"`
	Rank             int      `bson:"rank"`
	RewardStatus     string   `bson:"rewardStatus"`
	SubmittedAt      int64    `bson:"submittedAt"`
	UpdatedAt        int64    `bson:"updatedAt"`
	ScoredBy         string   `bson:"scoredBy"`
	ScoredAt         int64    `bson:"scoredAt"`
}

type contestRewardDoc struct {
	ID           string `bson:"id"`
	ContestID    string `bson:"contestId"`
	EntryID      string `bson:"entryId"`
	AccountID    string `bson:"accountId"`
	UID          int64  `bson:"uid"`
	Rank         int    `bson:"rank"`
	TierTitle    string `bson:"tierTitle"`
	Coins        int64  `bson:"coins"`
	BadgeCode    string `bson:"badgeCode"`
	CoinTxID     string `bson:"coinTxId"`
	CoinEntryID  string `bson:"coinEntryId"`
	CreditStatus string `bson:"creditStatus"`
	IssuedAt     int64  `bson:"issuedAt"`
	IssuedBy     string `bson:"issuedBy"`
}

func toContestModel(d contestDoc) api.Contest {
	tags := d.TagNames
	if tags == nil {
		tags = []string{}
	}
	tiers := make([]api.RewardTier, 0, len(d.RewardTiers))
	for _, t := range d.RewardTiers {
		tiers = append(tiers, api.RewardTier{
			RankFrom:  t.RankFrom,
			RankTo:    t.RankTo,
			Coins:     t.Coins,
			BadgeCode: t.BadgeCode,
			Title:     t.Title,
		})
	}
	return api.Contest{
		ID:                 d.ID,
		Slug:               d.Slug,
		Title:              d.Title,
		Description:        d.Description,
		CoverURL:           d.CoverURL,
		TagNames:           tags,
		Status:             d.Status,
		StartAt:            d.StartAt,
		EndAt:              d.EndAt,
		JudgeWeightPercent: d.JudgeWeightPercent,
		PrizePoolCoins:     d.PrizePoolCoins,
		RewardTiers:        tiers,
		EntryCount:         d.EntryCount,
		CreatedAt:          d.CreatedAt,
		UpdatedAt:          d.UpdatedAt,
		UpdatedBy:          d.UpdatedBy,
		SettledAt:          d.SettledAt,
	}
}

func toRewardTierDocs(tiers []api.RewardTier) []rewardTierDoc {
	out := make([]rewardTierDoc, 0, len(tiers))
	for _, t := range tiers {
		out = append(out, rewardTierDoc{
			RankFrom:  t.RankFrom,
			RankTo:    t.RankTo,
			Coins:     t.Coins,
			BadgeCode: strings.TrimSpace(t.BadgeCode),
			Title:     strings.TrimSpace(t.Title),
		})
	}
	return out
}

func toContestEntryModel(d contestEntryDoc) api.ContestEntry {
	matched := d.MatchedTags
	if matched == nil {
		matched = []string{}
	}
	return api.ContestEntry{
		ID:               d.ID,
		ContestID:        d.ContestID,
		WorkType:         d.WorkType,
		WorkRef:          d.WorkRef,
		WorkTitle:        d.WorkTitle,
		MatchedTags:      matched,
		AuthorAccountID:  d.AuthorAccountID,
		AuthorUID:        d.AuthorUID,
		EnrollmentSource: d.EnrollmentSource,
		PopularityScore:  d.PopularityScore,
		JudgeScore:       d.JudgeScore,
		FinalScore:       d.FinalScore,
		Rank:             d.Rank,
		RewardStatus:     d.RewardStatus,
		SubmittedAt:      d.SubmittedAt,
		UpdatedAt:        d.UpdatedAt,
		ScoredBy:         d.ScoredBy,
		ScoredAt:         d.ScoredAt,
	}
}

func toContestRewardModel(d contestRewardDoc) api.ContestRewardRecord {
	return api.ContestRewardRecord{
		ID:           d.ID,
		ContestID:    d.ContestID,
		EntryID:      d.EntryID,
		AccountID:    d.AccountID,
		UID:          d.UID,
		Rank:         d.Rank,
		TierTitle:    d.TierTitle,
		Coins:        d.Coins,
		BadgeCode:    d.BadgeCode,
		CoinTxID:     d.CoinTxID,
		CoinEntryID:  d.CoinEntryID,
		CreditStatus: d.CreditStatus,
		IssuedAt:     d.IssuedAt,
		IssuedBy:     d.IssuedBy,
	}
}

func normalizeTagNames(tags []string) ([]string, bool) {
	if len(tags) > api.MaxContestTags {
		return nil, false
	}
	seen := make(map[string]bool, len(tags))
	out := make([]string, 0, len(tags))
	for _, raw := range tags {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if utf8.RuneCountInString(trimmed) > api.MaxTagNameRunes {
			return nil, false
		}
		key := strings.ToLower(trimmed)
		if !seen[key] {
			seen[key] = true
			out = append(out, trimmed)
		}
	}
	return out, true
}

func validateContest(c api.Contest) error {
	if !api.ValidSlug(c.Slug) {
		return api.ErrInvalidInput
	}
	if c.Title == "" || utf8.RuneCountInString(c.Title) > api.MaxTitleRunes {
		return api.ErrInvalidInput
	}
	if utf8.RuneCountInString(c.Description) > api.MaxDescriptionRunes {
		return api.ErrInvalidInput
	}
	if !api.ValidSafeURL(c.CoverURL) {
		return api.ErrInvalidInput
	}
	if !api.ValidContestStatus(c.Status) {
		return api.ErrInvalidInput
	}
	if c.StartAt < 0 || c.EndAt < 0 || (c.StartAt > 0 && c.EndAt > 0 && c.EndAt <= c.StartAt) {
		return api.ErrInvalidInput
	}
	if c.JudgeWeightPercent < 0 || c.JudgeWeightPercent > 100 {
		return api.ErrInvalidInput
	}
	if c.PrizePoolCoins < 0 {
		return api.ErrInvalidInput
	}
	if !domain.ValidateRewardTiers(c.RewardTiers) {
		return api.ErrInvalidInput
	}
	return nil
}

func (s *OperationsStore) ListContests(ctx context.Context, q api.ListContestsQuery) ([]api.Contest, int64, error) {
	col, err := s.colRead(colContests)
	if err != nil {
		return nil, 0, err
	}
	filter := bson.M{}
	if st := strings.TrimSpace(q.Status); st != "" {
		filter["status"] = st
	}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePagination(q.Page, q.PageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{
			{Key: "startAt", Value: -1},
			{Key: "createdAt", Value: -1},
			{Key: "id", Value: 1},
		}).
		SetSkip(int64((page-1)*pageSize)).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		_ = cur.Close(ctx) // Cursor decoding finished; releasing server cursor preserves returned slice.
	}()

	var docs []contestDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Contest, 0, len(docs))
	for _, d := range docs {
		out = append(out, toContestModel(d))
	}
	return out, total, nil
}

func (s *OperationsStore) GetContest(ctx context.Context, contestID string) (api.Contest, error) {
	contestID = strings.TrimSpace(contestID)
	if contestID == "" {
		return api.Contest{}, api.ErrContestNotFound
	}
	col, err := s.colRead(colContests)
	if err != nil {
		return api.Contest{}, err
	}
	var doc contestDoc
	if err := col.FindOne(ctx, bson.M{"$or": bson.A{bson.M{"id": contestID}, bson.M{"slug": api.NormalizeSlug(contestID)}}}).Decode(&doc); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.Contest{}, api.ErrContestNotFound
		}
		return api.Contest{}, err
	}
	return toContestModel(doc), nil
}

func (s *OperationsStore) CreateContest(ctx context.Context, in api.Contest) (api.Contest, error) {
	now := s.nowMilli(in.UpdatedAt)
	in.Slug = api.NormalizeSlug(in.Slug)
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	in.CoverURL = strings.TrimSpace(in.CoverURL)
	if strings.TrimSpace(in.Status) == "" {
		in.Status = api.ContestStatusDraft
	} else {
		in.Status = api.NormalizeSlug(in.Status)
	}
	tags, ok := normalizeTagNames(in.TagNames)
	if !ok {
		return api.Contest{}, api.ErrInvalidInput
	}
	in.TagNames = tags
	if err := validateContest(in); err != nil {
		return api.Contest{}, err
	}

	id, err := newID(now)
	if err != nil {
		return api.Contest{}, err
	}
	doc := contestDoc{
		ID:                 id,
		Slug:               in.Slug,
		Title:              in.Title,
		Description:        in.Description,
		CoverURL:           in.CoverURL,
		TagNames:           in.TagNames,
		Status:             in.Status,
		StartAt:            in.StartAt,
		EndAt:              in.EndAt,
		JudgeWeightPercent: in.JudgeWeightPercent,
		PrizePoolCoins:     in.PrizePoolCoins,
		RewardTiers:        toRewardTierDocs(in.RewardTiers),
		EntryCount:         0,
		CreatedAt:          now,
		UpdatedAt:          now,
		UpdatedBy:          strings.TrimSpace(in.UpdatedBy),
	}
	col, err := s.colPrimary(colContests)
	if err != nil {
		return api.Contest{}, err
	}
	if _, err := col.InsertOne(ctx, doc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return api.Contest{}, api.ErrContestSlugTaken
		}
		return api.Contest{}, err
	}
	return toContestModel(doc), nil
}

func (s *OperationsStore) UpdateContest(ctx context.Context, contestID string, patch api.ContestPatch) (api.Contest, error) {
	contestID = strings.TrimSpace(contestID)
	if contestID == "" {
		return api.Contest{}, api.ErrContestNotFound
	}
	col, err := s.colPrimary(colContests)
	if err != nil {
		return api.Contest{}, err
	}
	var existing contestDoc
	if err := col.FindOne(ctx, bson.M{"id": contestID}).Decode(&existing); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.Contest{}, api.ErrContestNotFound
		}
		return api.Contest{}, err
	}

	merged := toContestModel(existing)
	if patch.Title != nil {
		merged.Title = strings.TrimSpace(*patch.Title)
	}
	if patch.Description != nil {
		merged.Description = strings.TrimSpace(*patch.Description)
	}
	if patch.CoverURL != nil {
		merged.CoverURL = strings.TrimSpace(*patch.CoverURL)
	}
	if patch.TagNamesSet {
		tags, ok := normalizeTagNames(patch.TagNames)
		if !ok {
			return api.Contest{}, api.ErrInvalidInput
		}
		merged.TagNames = tags
	}
	if patch.Status != nil {
		merged.Status = api.NormalizeSlug(*patch.Status)
	}
	if patch.StartAt != nil {
		merged.StartAt = *patch.StartAt
	}
	if patch.EndAt != nil {
		merged.EndAt = *patch.EndAt
	}
	if patch.JudgeWeightPercent != nil {
		merged.JudgeWeightPercent = *patch.JudgeWeightPercent
	}
	if patch.PrizePoolCoins != nil {
		merged.PrizePoolCoins = *patch.PrizePoolCoins
	}
	if patch.RewardTiersSet {
		merged.RewardTiers = patch.RewardTiers
	}
	merged.UpdatedAt = s.nowMilli(patch.UpdatedAt)
	merged.UpdatedBy = strings.TrimSpace(patch.UpdatedBy)

	if err := validateContest(merged); err != nil {
		return api.Contest{}, err
	}

	_, err = col.UpdateOne(ctx, bson.M{"id": contestID}, bson.M{
		"$set": bson.M{
			"title":              merged.Title,
			"description":        merged.Description,
			"coverUrl":           merged.CoverURL,
			"tagNames":           merged.TagNames,
			"status":             merged.Status,
			"startAt":            merged.StartAt,
			"endAt":              merged.EndAt,
			"judgeWeightPercent": merged.JudgeWeightPercent,
			"prizePoolCoins":     merged.PrizePoolCoins,
			"rewardTiers":        toRewardTierDocs(merged.RewardTiers),
			"updatedAt":          merged.UpdatedAt,
			"updatedBy":          merged.UpdatedBy,
		},
	})
	if err != nil {
		return api.Contest{}, err
	}
	return merged, nil
}

func (s *OperationsStore) ListContestEntries(ctx context.Context, q api.ListContestEntriesQuery) ([]api.ContestEntry, int64, error) {
	contestID := strings.TrimSpace(q.ContestID)
	if contestID == "" {
		return nil, 0, api.ErrContestNotFound
	}
	contest, err := s.GetContest(ctx, contestID)
	if err != nil {
		return nil, 0, err
	}
	col, err := s.colRead(colContestEntries)
	if err != nil {
		return nil, 0, err
	}
	filter := bson.M{"contestId": contest.ID}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePagination(q.Page, q.PageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{
			{Key: "finalScore", Value: -1},
			{Key: "judgeScore", Value: -1},
			{Key: "popularityScore", Value: -1},
			{Key: "submittedAt", Value: 1},
			{Key: "id", Value: 1},
		}).
		SetSkip(int64((page-1)*pageSize)).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		_ = cur.Close(ctx) // Cursor decoding finished; releasing server cursor preserves returned slice.
	}()

	var docs []contestEntryDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.ContestEntry, 0, len(docs))
	for idx, d := range docs {
		entry := toContestEntryModel(d)
		if entry.Rank <= 0 {
			entry.Rank = (page-1)*pageSize + idx + 1
		}
		out = append(out, entry)
	}
	return out, total, nil
}

func (s *OperationsStore) SubmitContestEntry(ctx context.Context, in api.SubmitContestEntryInput) (api.ContestEntry, error) {
	contestID := strings.TrimSpace(in.ContestID)
	workType := api.NormalizeSlug(in.WorkType)
	workRef := strings.TrimSpace(in.WorkRef)
	authorID := strings.TrimSpace(in.AuthorAccountID)
	if contestID == "" || workType == "" || len(workType) > api.MaxWorkTypeLen || workRef == "" || len(workRef) > api.MaxWorkRefLen || authorID == "" {
		return api.ContestEntry{}, api.ErrInvalidInput
	}
	if in.PopularityScore < 0 || math.IsNaN(in.PopularityScore) || math.IsInf(in.PopularityScore, 0) {
		return api.ContestEntry{}, api.ErrInvalidInput
	}
	now := s.nowMilli(in.Now)
	cfg := s.settings(ctx)

	var created api.ContestEntry
	err := s.withTx(ctx, func(txCtx context.Context) error {
		contestCol, err := s.colPrimary(colContests)
		if err != nil {
			return err
		}
		entryCol, err := s.colPrimary(colContestEntries)
		if err != nil {
			return err
		}

		var contest contestDoc
		if err := contestCol.FindOne(txCtx, bson.M{"id": contestID}).Decode(&contest); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrContestNotFound
			}
			return err
		}
		if contest.Status != api.ContestStatusOpen {
			return api.ErrContestNotOpen
		}
		if (contest.StartAt > 0 && now < contest.StartAt) || (contest.EndAt > 0 && now >= contest.EndAt) {
			return api.ErrContestNotOpen
		}

		userCount, err := entryCol.CountDocuments(txCtx, bson.M{
			"contestId":       contest.ID,
			"authorAccountId": authorID,
		})
		if err != nil {
			return err
		}
		if int(userCount) >= cfg.ContestMaxEntriesPerUser {
			return api.ErrContestEntryLimit
		}

		entryID, err := newID(now)
		if err != nil {
			return err
		}
		source := strings.TrimSpace(in.EnrollmentSource)
		if source == "" {
			source = api.EnrollmentSourceManual
		}
		matchedTags := in.MatchedTags
		if matchedTags == nil {
			matchedTags = []string{}
		}
		finalScore := domain.ComputeFinalScore(in.PopularityScore, 0, contest.JudgeWeightPercent)
		doc := contestEntryDoc{
			ID:               entryID,
			ContestID:        contest.ID,
			WorkType:         workType,
			WorkRef:          workRef,
			WorkTitle:        strings.TrimSpace(in.WorkTitle),
			MatchedTags:      matchedTags,
			AuthorAccountID:  authorID,
			AuthorUID:        in.AuthorUID,
			EnrollmentSource: source,
			PopularityScore:  in.PopularityScore,
			JudgeScore:       0,
			FinalScore:       finalScore,
			Rank:             0,
			RewardStatus:     api.RewardStatusPending,
			SubmittedAt:      now,
			UpdatedAt:        now,
		}
		if _, err := entryCol.InsertOne(txCtx, doc); err != nil {
			if mongo.IsDuplicateKeyError(err) {
				return api.ErrContestEntryExists
			}
			return err
		}
		if _, err := contestCol.UpdateOne(txCtx, bson.M{"id": contest.ID}, bson.M{
			"$inc": bson.M{"entryCount": int64(1)},
			"$set": bson.M{"updatedAt": now},
		}); err != nil {
			return err
		}
		created = toContestEntryModel(doc)
		return nil
	})
	if err != nil {
		return api.ContestEntry{}, err
	}
	return created, nil
}

func (s *OperationsStore) SyncContestEntries(ctx context.Context, in api.SyncContestEntriesInput) (api.SyncContestEntriesResult, error) {
	contestID := strings.TrimSpace(in.ContestID)
	if contestID == "" || len(in.Candidates) == 0 || len(in.Candidates) > api.MaxSyncBatchSize {
		return api.SyncContestEntriesResult{}, api.ErrInvalidInput
	}
	now := s.nowMilli(in.Now)

	contestCol, err := s.colPrimary(colContests)
	if err != nil {
		return api.SyncContestEntriesResult{}, err
	}
	entryCol, err := s.colPrimary(colContestEntries)
	if err != nil {
		return api.SyncContestEntriesResult{}, err
	}

	var contest contestDoc
	if err := contestCol.FindOne(ctx, bson.M{"id": contestID}).Decode(&contest); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.SyncContestEntriesResult{}, api.ErrContestNotFound
		}
		return api.SyncContestEntriesResult{}, err
	}
	if contest.Status != api.ContestStatusOpen && contest.Status != api.ContestStatusJudging {
		return api.SyncContestEntriesResult{}, api.ErrContestInvalidStatus
	}

	result := api.SyncContestEntriesResult{
		ContestID: contest.ID,
		Entries:   make([]api.ContestEntry, 0, len(in.Candidates)),
	}

	for _, cand := range in.Candidates {
		workType := api.NormalizeSlug(cand.WorkType)
		workRef := strings.TrimSpace(cand.WorkRef)
		authorID := strings.TrimSpace(cand.AuthorAccountID)
		if workType == "" || len(workType) > api.MaxWorkTypeLen || workRef == "" || len(workRef) > api.MaxWorkRefLen || authorID == "" {
			result.Skipped++
			continue
		}
		if cand.PopularityScore < 0 || math.IsNaN(cand.PopularityScore) || math.IsInf(cand.PopularityScore, 0) {
			result.Skipped++
			continue
		}

		matchedTags := domain.MatchContestTags(contest.TagNames, cand.Tags)
		if in.RequireTagMatch && len(contest.TagNames) > 0 && len(matchedTags) == 0 {
			result.Skipped++
			continue
		}
		if matchedTags == nil {
			matchedTags = []string{}
		}

		var existing contestEntryDoc
		findErr := entryCol.FindOne(ctx, bson.M{
			"contestId": contest.ID,
			"workType":  workType,
			"workRef":   workRef,
		}).Decode(&existing)
		if findErr == nil {
			if in.UpdatePopularity {
				newFinal := domain.ComputeFinalScore(cand.PopularityScore, existing.JudgeScore, contest.JudgeWeightPercent)
				if _, upErr := entryCol.UpdateOne(ctx, bson.M{"id": existing.ID}, bson.M{
					"$set": bson.M{
						"popularityScore": cand.PopularityScore,
						"finalScore":      newFinal,
						"updatedAt":       now,
					},
				}); upErr != nil {
					return api.SyncContestEntriesResult{}, upErr
				}
				existing.PopularityScore = cand.PopularityScore
				existing.FinalScore = newFinal
				existing.UpdatedAt = now
				result.Updated++
				result.Entries = append(result.Entries, toContestEntryModel(existing))
			} else {
				result.Skipped++
			}
			continue
		}
		if !errors.Is(findErr, mongo.ErrNoDocuments) {
			return api.SyncContestEntriesResult{}, findErr
		}

		entryID, idErr := newID(now)
		if idErr != nil {
			return api.SyncContestEntriesResult{}, idErr
		}
		finalScore := domain.ComputeFinalScore(cand.PopularityScore, 0, contest.JudgeWeightPercent)
		doc := contestEntryDoc{
			ID:               entryID,
			ContestID:        contest.ID,
			WorkType:         workType,
			WorkRef:          workRef,
			WorkTitle:        strings.TrimSpace(cand.WorkTitle),
			MatchedTags:      matchedTags,
			AuthorAccountID:  authorID,
			AuthorUID:        cand.AuthorUID,
			EnrollmentSource: api.EnrollmentSourceTagSync,
			PopularityScore:  cand.PopularityScore,
			JudgeScore:       0,
			FinalScore:       finalScore,
			Rank:             0,
			RewardStatus:     api.RewardStatusPending,
			SubmittedAt:      now,
			UpdatedAt:        now,
		}
		if _, insErr := entryCol.InsertOne(ctx, doc); insErr != nil {
			if mongo.IsDuplicateKeyError(insErr) {
				result.Skipped++
				continue
			}
			return api.SyncContestEntriesResult{}, insErr
		}
		result.Enrolled++
		result.Entries = append(result.Entries, toContestEntryModel(doc))
	}

	if result.Enrolled > 0 {
		if _, err := contestCol.UpdateOne(ctx, bson.M{"id": contest.ID}, bson.M{
			"$inc": bson.M{"entryCount": int64(result.Enrolled)},
			"$set": bson.M{"updatedAt": now},
		}); err != nil {
			return api.SyncContestEntriesResult{}, err
		}
	}
	return result, nil
}

func (s *OperationsStore) ScoreContestEntry(ctx context.Context, in api.ScoreContestEntryInput) (api.ContestEntry, error) {
	contestID := strings.TrimSpace(in.ContestID)
	entryID := strings.TrimSpace(in.EntryID)
	if contestID == "" || entryID == "" {
		return api.ContestEntry{}, api.ErrContestEntryNotFound
	}
	if in.JudgeScore < 0 || math.IsNaN(in.JudgeScore) || math.IsInf(in.JudgeScore, 0) {
		return api.ContestEntry{}, api.ErrInvalidInput
	}
	if in.PopularityScore != nil && (*in.PopularityScore < 0 || math.IsNaN(*in.PopularityScore) || math.IsInf(*in.PopularityScore, 0)) {
		return api.ContestEntry{}, api.ErrInvalidInput
	}
	now := s.nowMilli(in.Now)

	contestCol, err := s.colPrimary(colContests)
	if err != nil {
		return api.ContestEntry{}, err
	}
	entryCol, err := s.colPrimary(colContestEntries)
	if err != nil {
		return api.ContestEntry{}, err
	}

	var contest contestDoc
	if err := contestCol.FindOne(ctx, bson.M{"id": contestID}).Decode(&contest); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.ContestEntry{}, api.ErrContestNotFound
		}
		return api.ContestEntry{}, err
	}
	if contest.Status == api.ContestStatusSettled || contest.Status == api.ContestStatusArchived {
		return api.ContestEntry{}, api.ErrContestInvalidStatus
	}

	var entry contestEntryDoc
	if err := entryCol.FindOne(ctx, bson.M{"id": entryID, "contestId": contest.ID}).Decode(&entry); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.ContestEntry{}, api.ErrContestEntryNotFound
		}
		return api.ContestEntry{}, err
	}

	popScore := entry.PopularityScore
	if in.PopularityScore != nil {
		popScore = *in.PopularityScore
	}
	finalScore := domain.ComputeFinalScore(popScore, in.JudgeScore, contest.JudgeWeightPercent)

	_, err = entryCol.UpdateOne(ctx, bson.M{"id": entry.ID}, bson.M{
		"$set": bson.M{
			"popularityScore": popScore,
			"judgeScore":      in.JudgeScore,
			"finalScore":      finalScore,
			"scoredBy":        strings.TrimSpace(in.JudgeAccountID),
			"scoredAt":        now,
			"updatedAt":       now,
		},
	})
	if err != nil {
		return api.ContestEntry{}, err
	}
	entry.PopularityScore = popScore
	entry.JudgeScore = in.JudgeScore
	entry.FinalScore = finalScore
	entry.ScoredBy = strings.TrimSpace(in.JudgeAccountID)
	entry.ScoredAt = now
	entry.UpdatedAt = now
	return toContestEntryModel(entry), nil
}

// SettleContest deterministically ranks all entries, writes immutable idempotent
// contest-reward-ledger rows per (contestId, entryId), and credits virtual coins
// via optional growth.coins@1 using deterministic idempotency keys.
func (s *OperationsStore) SettleContest(ctx context.Context, contestID, adminAccountID string, now int64) (api.SettleContestOutcome, error) {
	contestID = strings.TrimSpace(contestID)
	if contestID == "" {
		return api.SettleContestOutcome{}, api.ErrContestNotFound
	}
	now = s.nowMilli(now)
	adminAccountID = strings.TrimSpace(adminAccountID)

	contestCol, err := s.colPrimary(colContests)
	if err != nil {
		return api.SettleContestOutcome{}, err
	}
	entryCol, err := s.colPrimary(colContestEntries)
	if err != nil {
		return api.SettleContestOutcome{}, err
	}
	rewardCol, err := s.colPrimary(colContestRewardLedger)
	if err != nil {
		return api.SettleContestOutcome{}, err
	}

	var contest contestDoc
	if err := contestCol.FindOne(ctx, bson.M{"id": contestID}).Decode(&contest); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.SettleContestOutcome{}, api.ErrContestNotFound
		}
		return api.SettleContestOutcome{}, err
	}
	if contest.Status != api.ContestStatusOpen && contest.Status != api.ContestStatusJudging && contest.Status != api.ContestStatusSettled {
		return api.SettleContestOutcome{}, api.ErrContestInvalidStatus
	}

	cur, err := entryCol.Find(ctx, bson.M{"contestId": contest.ID})
	if err != nil {
		return api.SettleContestOutcome{}, err
	}
	defer func() {
		_ = cur.Close(ctx) // Cursor decoding finished; releasing server cursor preserves decoded entries.
	}()
	var entryDocs []contestEntryDoc
	if err := cur.All(ctx, &entryDocs); err != nil {
		return api.SettleContestOutcome{}, err
	}

	entries := make([]api.ContestEntry, 0, len(entryDocs))
	for _, d := range entryDocs {
		entries = append(entries, toContestEntryModel(d))
	}
	ranked := domain.RankContestEntries(entries, contest.JudgeWeightPercent)
	modelContest := toContestModel(contest)

	outcome := api.SettleContestOutcome{
		ContestID:   contest.ID,
		Status:      api.ContestStatusSettled,
		RankedCount: len(ranked),
		Rewards:     make([]api.ContestRewardRecord, 0),
		SettledAt:   contest.SettledAt,
	}
	if outcome.SettledAt <= 0 {
		outcome.SettledAt = now
	}

	for _, entry := range ranked {
		tier, hasTier := domain.MatchRewardTier(modelContest.RewardTiers, entry.Rank)
		rewardStatus := entry.RewardStatus
		if hasTier {
			rewardStatus = api.RewardStatusIssued
		}
		if _, upErr := entryCol.UpdateOne(ctx, bson.M{"id": entry.ID}, bson.M{
			"$set": bson.M{
				"finalScore":   entry.FinalScore,
				"rank":         entry.Rank,
				"rewardStatus": rewardStatus,
				"updatedAt":    now,
			},
		}); upErr != nil {
			return api.SettleContestOutcome{}, upErr
		}
		if !hasTier {
			continue
		}

		// Idempotency check on (contestId, entryId) in immutable contest-reward-ledger.
		var existingReward contestRewardDoc
		findErr := rewardCol.FindOne(ctx, bson.M{
			"contestId": contest.ID,
			"entryId":   entry.ID,
		}).Decode(&existingReward)
		if findErr == nil {
			// Retry coin credit only if previously failed/uncredited and coins ledger is now available.
			if existingReward.Coins > 0 && existingReward.CreditStatus != api.CreditStatusCredited && s.Coins != nil {
				res, cErr := s.Coins.Credit(ctx, CoinTransferInput{
					AccountID:      existingReward.AccountID,
					Counterparty:   api.SystemTreasuryAccount,
					Amount:         existingReward.Coins,
					Reason:         api.CoinReasonContestReward,
					RefKind:        "contest_entry",
					RefID:          contest.ID + ":" + entry.ID,
					IdempotencyKey: "contest_reward:" + contest.ID + ":" + entry.ID,
					Now:            now,
				})
				if cErr == nil {
					existingReward.CoinTxID = res.TxID
					existingReward.CoinEntryID = res.EntryID
					existingReward.CreditStatus = api.CreditStatusCredited
					if _, upRewardErr := rewardCol.UpdateOne(ctx, bson.M{"id": existingReward.ID}, bson.M{
						"$set": bson.M{
							"coinTxId":     res.TxID,
							"coinEntryId":  res.EntryID,
							"creditStatus": api.CreditStatusCredited,
						},
					}); upRewardErr != nil {
						return api.SettleContestOutcome{}, upRewardErr
					}
				}
			}
			outcome.AlreadyIssued++
			outcome.TotalCoinsIssued += existingReward.Coins
			outcome.Rewards = append(outcome.Rewards, toContestRewardModel(existingReward))
			continue
		}
		if !errors.Is(findErr, mongo.ErrNoDocuments) {
			return api.SettleContestOutcome{}, findErr
		}

		rewardID, idErr := newID(now)
		if idErr != nil {
			return api.SettleContestOutcome{}, idErr
		}
		creditStatus := api.CreditStatusNotApplicable
		var coinTxID, coinEntryID string
		if tier.Coins > 0 {
			if s.Coins != nil {
				res, cErr := s.Coins.Credit(ctx, CoinTransferInput{
					AccountID:      entry.AuthorAccountID,
					Counterparty:   api.SystemTreasuryAccount,
					Amount:         tier.Coins,
					Reason:         api.CoinReasonContestReward,
					RefKind:        "contest_entry",
					RefID:          contest.ID + ":" + entry.ID,
					IdempotencyKey: "contest_reward:" + contest.ID + ":" + entry.ID,
					Now:            now,
				})
				if cErr != nil {
					creditStatus = api.CreditStatusFailed
				} else {
					creditStatus = api.CreditStatusCredited
					coinTxID = res.TxID
					coinEntryID = res.EntryID
				}
			} else {
				creditStatus = api.CreditStatusSkippedNoPort
			}
		}

		rec := contestRewardDoc{
			ID:           rewardID,
			ContestID:    contest.ID,
			EntryID:      entry.ID,
			AccountID:    entry.AuthorAccountID,
			UID:          entry.AuthorUID,
			Rank:         entry.Rank,
			TierTitle:    tier.Title,
			Coins:        tier.Coins,
			BadgeCode:    tier.BadgeCode,
			CoinTxID:     coinTxID,
			CoinEntryID:  coinEntryID,
			CreditStatus: creditStatus,
			IssuedAt:     now,
			IssuedBy:     adminAccountID,
		}
		if _, insErr := rewardCol.InsertOne(ctx, rec); insErr != nil {
			if mongo.IsDuplicateKeyError(insErr) {
				var dup contestRewardDoc
				if dErr := rewardCol.FindOne(ctx, bson.M{"contestId": contest.ID, "entryId": entry.ID}).Decode(&dup); dErr == nil {
					outcome.AlreadyIssued++
					outcome.TotalCoinsIssued += dup.Coins
					outcome.Rewards = append(outcome.Rewards, toContestRewardModel(dup))
					continue
				}
			}
			return api.SettleContestOutcome{}, insErr
		}
		outcome.NewlyIssued++
		outcome.TotalCoinsIssued += rec.Coins
		outcome.Rewards = append(outcome.Rewards, toContestRewardModel(rec))
	}

	if _, err := contestCol.UpdateOne(ctx, bson.M{"id": contest.ID}, bson.M{
		"$set": bson.M{
			"status":    api.ContestStatusSettled,
			"settledAt": outcome.SettledAt,
			"updatedAt": now,
			"updatedBy": adminAccountID,
		},
	}); err != nil {
		return api.SettleContestOutcome{}, err
	}
	return outcome, nil
}

func (s *OperationsStore) ListContestRewards(ctx context.Context, contestID string) ([]api.ContestRewardRecord, error) {
	contestID = strings.TrimSpace(contestID)
	if contestID == "" {
		return nil, api.ErrContestNotFound
	}
	contest, err := s.GetContest(ctx, contestID)
	if err != nil {
		return nil, err
	}
	col, err := s.colRead(colContestRewardLedger)
	if err != nil {
		return nil, err
	}
	cur, err := col.Find(ctx, bson.M{"contestId": contest.ID}, options.Find().SetSort(bson.D{
		{Key: "rank", Value: 1},
		{Key: "issuedAt", Value: 1},
	}))
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = cur.Close(ctx) // Cursor decoding finished; releasing server cursor preserves reward ledger slice.
	}()

	var docs []contestRewardDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]api.ContestRewardRecord, 0, len(docs))
	for _, d := range docs {
		out = append(out, toContestRewardModel(d))
	}
	return out, nil
}
