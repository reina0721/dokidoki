package store

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/internal/ledger"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func validateQuizQuestionFields(category, prompt string, optionsList []string, correctIndex int, difficulty string) (string, string, []string, string, error) {
	cat := api.NormalizeSlug(category)
	if !api.ValidCategorySlug(cat) {
		return "", "", nil, "", api.ErrInvalidQuizCategory
	}
	trimmedPrompt := strings.TrimSpace(prompt)
	if trimmedPrompt == "" || utf8.RuneCountInString(trimmedPrompt) > api.MaxPromptRunes {
		return "", "", nil, "", api.ErrInvalidInput
	}
	if len(optionsList) < api.MinQuizOptions || len(optionsList) > api.MaxQuizOptions {
		return "", "", nil, "", api.ErrInvalidInput
	}
	cleanedOpts := make([]string, len(optionsList))
	for i, opt := range optionsList {
		t := strings.TrimSpace(opt)
		if t == "" || utf8.RuneCountInString(t) > api.MaxOptionRunes {
			return "", "", nil, "", api.ErrInvalidInput
		}
		cleanedOpts[i] = t
	}
	if correctIndex < 0 || correctIndex >= len(cleanedOpts) {
		return "", "", nil, "", api.ErrInvalidInput
	}
	diff := api.NormalizeSlug(difficulty)
	if diff == "" {
		diff = api.QuizDifficultyMedium
	}
	if !api.ValidQuizDifficulty(diff) {
		return "", "", nil, "", api.ErrInvalidInput
	}
	return cat, trimmedPrompt, cleanedOpts, diff, nil
}

// CreateQuizSession randomly draws active questions using crypto/rand and creates a time-limited quiz session.
func (s *GrowthStore) CreateQuizSession(ctx context.Context, accountID string, uid int64, category string, now int64) (api.QuizSession, error) {
	cat := api.NormalizeSlug(category)
	if !api.ValidCategorySlug(cat) {
		return api.QuizSession{}, api.ErrInvalidQuizCategory
	}
	qCol, err := s.colRead(colQuizQuestions)
	if err != nil {
		return api.QuizSession{}, err
	}
	sCol, err := s.colPrimary(colQuizSessions)
	if err != nil {
		return api.QuizSession{}, err
	}

	cur, err := qCol.Find(ctx, bson.M{"category": cat, "active": true})
	if err != nil {
		return api.QuizSession{}, err
	}
	defer func() {
		// Cursor close errors cannot alter already loaded quiz bank questions.
		_ = cur.Close(ctx)
	}()
	var pool []api.QuizQuestion
	for cur.Next(ctx) {
		var d quizQuestionDoc
		if decErr := cur.Decode(&d); decErr != nil {
			return api.QuizSession{}, decErr
		}
		pool = append(pool, toQuizQuestion(d))
	}
	if err := cur.Err(); err != nil {
		return api.QuizSession{}, err
	}
	if len(pool) == 0 {
		return api.QuizSession{}, api.ErrQuizBankEmpty
	}

	cfg := s.settings(ctx)
	selected, err := ledger.SelectRandomQuestions(pool, cfg.QuizQuestionCount)
	if err != nil {
		return api.QuizSession{}, err
	}
	now = s.nowMilli(now)
	sessionID, err := newID(now)
	if err != nil {
		return api.QuizSession{}, err
	}
	qIDs := make([]string, len(selected))
	for i, q := range selected {
		qIDs[i] = q.QuestionID
	}
	expiresAt := now + int64(cfg.QuizDurationSeconds)*1000
	doc := quizSessionDoc{
		SessionID:   sessionID,
		AccountID:   accountID,
		UID:         uid,
		Category:    cat,
		QuestionIDs: qIDs,
		StartedAt:   now,
		ExpiresAt:   expiresAt,
		TotalCount:  len(selected),
		PassScore:   cfg.QuizPassScore,
		Status:      api.QuizStatusInProgress,
	}
	if _, err := sCol.InsertOne(ctx, doc); err != nil {
		return api.QuizSession{}, err
	}
	sess := toQuizSession(doc)
	sess.Questions = selected
	return sess, nil
}

// SubmitQuizSession enforces expiry and single-use CAS submit, grades answers,
// and promotes formal membership or unlocks the target partition with EXP reward.
func (s *GrowthStore) SubmitQuizSession(ctx context.Context, in api.SubmitQuizInput) (api.SubmitQuizOutcome, error) {
	sessionID := strings.TrimSpace(in.SessionID)
	if sessionID == "" {
		return api.SubmitQuizOutcome{}, api.ErrQuizSessionNotFound
	}
	now := s.nowMilli(in.Now)
	cfg := s.settings(ctx)

	var out api.SubmitQuizOutcome
	err := s.withTxRetry(ctx, func(txCtx context.Context) error {
		out = api.SubmitQuizOutcome{}
		sCol, colErr := s.colPrimary(colQuizSessions)
		if colErr != nil {
			return colErr
		}
		qCol, colErr := s.colPrimary(colQuizQuestions)
		if colErr != nil {
			return colErr
		}
		acctCol, colErr := s.colPrimary(colAccounts)
		if colErr != nil {
			return colErr
		}

		var sessDoc quizSessionDoc
		findErr := sCol.FindOne(txCtx, bson.M{"sessionId": sessionID, "accountId": in.AccountID}).Decode(&sessDoc)
		if errors.Is(findErr, mongo.ErrNoDocuments) {
			return api.ErrQuizSessionNotFound
		}
		if findErr != nil {
			return findErr
		}
		if sessDoc.Status == api.QuizStatusSubmitted {
			return api.ErrQuizAlreadySubmitted
		}
		if sessDoc.Status == api.QuizStatusExpired || now > sessDoc.ExpiresAt {
			// Mark expired idempotently if still open.
			if _, expErr := sCol.UpdateOne(
				txCtx,
				bson.M{"sessionId": sessionID, "accountId": in.AccountID, "status": api.QuizStatusInProgress},
				bson.M{"$set": bson.M{"status": api.QuizStatusExpired}},
			); expErr != nil {
				return expErr
			}
			return api.ErrQuizSessionExpired
		}

		// Load session questions for grading.
		cur, qErr := qCol.Find(txCtx, bson.M{"questionId": bson.M{"$in": sessDoc.QuestionIDs}})
		if qErr != nil {
			return qErr
		}
		qMap := make(map[string]api.QuizQuestion, len(sessDoc.QuestionIDs))
		for cur.Next(txCtx) {
			var qd quizQuestionDoc
			if decErr := cur.Decode(&qd); decErr != nil {
				// Close cursor before propagating decode failure from quiz submit transaction.
				_ = cur.Close(txCtx)
				return decErr
			}
			qMap[qd.QuestionID] = toQuizQuestion(qd)
		}
		curErr := cur.Err()
		// Cursor drained before grading; close error cannot alter loaded questions.
		_ = cur.Close(txCtx)
		if curErr != nil {
			return curErr
		}
		orderedQuestions := make([]api.QuizQuestion, 0, len(sessDoc.QuestionIDs))
		for _, id := range sessDoc.QuestionIDs {
			if q, ok := qMap[id]; ok {
				orderedQuestions = append(orderedQuestions, q)
			}
		}

		passThreshold := sessDoc.PassScore
		if passThreshold <= 0 {
			passThreshold = cfg.QuizPassScore
		}
		correct, total, score, passed := ledger.GradeQuiz(orderedQuestions, in.Answers, passThreshold)

		// Single-use atomic CAS transition from in_progress -> submitted within expiresAt.
		var updatedSess quizSessionDoc
		casErr := sCol.FindOneAndUpdate(
			txCtx,
			bson.M{
				"sessionId": sessionID,
				"accountId": in.AccountID,
				"status":    api.QuizStatusInProgress,
				"expiresAt": bson.M{"$gte": now},
			},
			bson.M{
				"$set": bson.M{
					"status":       api.QuizStatusSubmitted,
					"submittedAt":  now,
					"score":        score,
					"correctCount": correct,
					"totalCount":   total,
					"passed":       passed,
				},
			},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&updatedSess)
		if errors.Is(casErr, mongo.ErrNoDocuments) {
			return api.ErrQuizAlreadySubmitted
		}
		if casErr != nil {
			return casErr
		}

		acctDoc, foundAcct, acctErr := s.loadAccountDoc(txCtx, acctCol, in.AccountID)
		if acctErr != nil {
			return acctErr
		}
		var (
			promotedFormal    bool
			unlockedPartition string
			expAwarded        int64
			totalExp          = acctDoc.TotalExp
			newLevel          = ledger.ComputeLevel(acctDoc.TotalExp, cfg.LevelThresholds)
		)

		if passed {
			shouldAwardExp := false
			if sessDoc.Category == api.QuizCategoryFormalMember {
				if !acctDoc.IsFormalMember {
					promotedFormal = true
					shouldAwardExp = true
					if !foundAcct {
						if _, insErr := acctCol.InsertOne(txCtx, accountDoc{
							ID:                 in.AccountID,
							AccountID:          in.AccountID,
							UID:                in.UID,
							IsFormalMember:     true,
							UnlockedPartitions: []string{},
							UpdatedAt:          now,
						}); insErr != nil {
							return insErr
						}
					} else {
						if _, upErr := acctCol.UpdateOne(
							txCtx,
							bson.M{"_id": in.AccountID},
							bson.M{"$set": bson.M{"isFormalMember": true, "updatedAt": now}},
						); upErr != nil {
							return upErr
						}
					}
				}
			} else {
				if !slices.Contains(acctDoc.UnlockedPartitions, sessDoc.Category) {
					unlockedPartition = sessDoc.Category
					shouldAwardExp = true
					if !foundAcct {
						if _, insErr := acctCol.InsertOne(txCtx, accountDoc{
							ID:                 in.AccountID,
							AccountID:          in.AccountID,
							UID:                in.UID,
							UnlockedPartitions: []string{sessDoc.Category},
							UpdatedAt:          now,
						}); insErr != nil {
							return insErr
						}
					} else {
						if _, upErr := acctCol.UpdateOne(
							txCtx,
							bson.M{"_id": in.AccountID},
							bson.M{
								"$addToSet": bson.M{"unlockedPartitions": sessDoc.Category},
								"$set":      bson.M{"updatedAt": now},
							},
						); upErr != nil {
							return upErr
						}
					}
				}
			}
			if shouldAwardExp && cfg.QuizPassExpReward > 0 {
				_, lvlAfter, totalAfter, _, expErr := s.applyExpDeltaInTx(
					txCtx,
					in.AccountID,
					in.UID,
					api.ExpActionQuizPass,
					cfg.QuizPassExpReward,
					ledger.UTCDateString(now),
					sessionID,
					"",
					cfg,
					now,
				)
				if expErr != nil {
					return expErr
				}
				expAwarded = cfg.QuizPassExpReward
				totalExp = totalAfter
				newLevel = lvlAfter
			}
		}

		out = api.SubmitQuizOutcome{
			Session:           toQuizSession(updatedSess),
			PromotedFormal:    promotedFormal,
			UnlockedPartition: unlockedPartition,
			ExpAwarded:        expAwarded,
			TotalExp:          totalExp,
			Level:             newLevel,
		}
		return nil
	})
	if err != nil {
		return api.SubmitQuizOutcome{}, err
	}
	if out.ExpAwarded > 0 {
		s.invalidateLevel(in.AccountID)
	}
	return out, nil
}

// ListQuizHistory returns paginated quiz sessions for an account.
func (s *GrowthStore) ListQuizHistory(ctx context.Context, q api.QuizHistoryQuery) ([]api.QuizSession, int64, error) {
	page, pageSize := normalizePagination(q.Page, q.PageSize)
	col, err := s.colRead(colQuizSessions)
	if err != nil {
		return nil, 0, err
	}
	filter := bson.M{"accountId": q.AccountID}
	if cat := api.NormalizeSlug(q.Category); cat != "" {
		filter["category"] = cat
	}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.QuizSession{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "startedAt", Value: -1}}).
		SetSkip(skip).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close errors cannot alter already decoded quiz history rows.
		_ = cur.Close(ctx)
	}()
	rows := make([]api.QuizSession, 0, pageSize)
	for cur.Next(ctx) {
		var d quizSessionDoc
		if decErr := cur.Decode(&d); decErr != nil {
			return nil, 0, decErr
		}
		rows = append(rows, toQuizSession(d))
	}
	if err := cur.Err(); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// ListQuizQuestions returns admin quiz bank entries with optional category and active filters.
func (s *GrowthStore) ListQuizQuestions(ctx context.Context, q api.ListQuizQuestionsQuery) ([]api.QuizQuestion, int64, error) {
	page, pageSize := normalizePagination(q.Page, q.PageSize)
	col, err := s.colRead(colQuizQuestions)
	if err != nil {
		return nil, 0, err
	}
	filter := bson.M{}
	if cat := api.NormalizeSlug(q.Category); cat != "" {
		filter["category"] = cat
	}
	if q.Active != nil {
		filter["active"] = *q.Active
	}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.QuizQuestion{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "questionId", Value: -1}}).
		SetSkip(skip).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close errors cannot alter already decoded quiz question pages.
		_ = cur.Close(ctx)
	}()
	rows := make([]api.QuizQuestion, 0, pageSize)
	for cur.Next(ctx) {
		var d quizQuestionDoc
		if decErr := cur.Decode(&d); decErr != nil {
			return nil, 0, decErr
		}
		rows = append(rows, toQuizQuestion(d))
	}
	if err := cur.Err(); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// CreateQuizQuestion inserts a new quiz bank question.
func (s *GrowthStore) CreateQuizQuestion(ctx context.Context, in api.CreateQuizQuestionInput) (api.QuizQuestion, error) {
	cat, prompt, opts, diff, err := validateQuizQuestionFields(in.Category, in.Prompt, in.Options, in.CorrectIndex, in.Difficulty)
	if err != nil {
		return api.QuizQuestion{}, err
	}
	col, err := s.colPrimary(colQuizQuestions)
	if err != nil {
		return api.QuizQuestion{}, err
	}
	now := s.nowMilli(in.Now)
	qID, err := newID(now)
	if err != nil {
		return api.QuizQuestion{}, err
	}
	doc := quizQuestionDoc{
		QuestionID:   qID,
		Category:     cat,
		Prompt:       prompt,
		Options:      opts,
		CorrectIndex: in.CorrectIndex,
		Difficulty:   diff,
		Active:       in.Active,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if _, err := col.InsertOne(ctx, doc); err != nil {
		return api.QuizQuestion{}, err
	}
	return toQuizQuestion(doc), nil
}

// UpdateQuizQuestion patches an existing quiz bank question.
func (s *GrowthStore) UpdateQuizQuestion(ctx context.Context, in api.UpdateQuizQuestionInput) (api.QuizQuestion, error) {
	qID := strings.TrimSpace(in.QuestionID)
	if qID == "" {
		return api.QuizQuestion{}, api.ErrQuizQuestionNotFound
	}
	col, err := s.colPrimary(colQuizQuestions)
	if err != nil {
		return api.QuizQuestion{}, err
	}
	var existing quizQuestionDoc
	if err := col.FindOne(ctx, bson.M{"questionId": qID}).Decode(&existing); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.QuizQuestion{}, api.ErrQuizQuestionNotFound
		}
		return api.QuizQuestion{}, err
	}

	cat := existing.Category
	if in.Category != nil {
		cat = *in.Category
	}
	prompt := existing.Prompt
	if in.Prompt != nil {
		prompt = *in.Prompt
	}
	opts := existing.Options
	if in.OptionsSet {
		opts = in.Options
	}
	correctIdx := existing.CorrectIndex
	if in.CorrectIndex != nil {
		correctIdx = *in.CorrectIndex
	}
	diff := existing.Difficulty
	if in.Difficulty != nil {
		diff = *in.Difficulty
	}
	active := existing.Active
	if in.Active != nil {
		active = *in.Active
	}

	cat, prompt, opts, diff, err = validateQuizQuestionFields(cat, prompt, opts, correctIdx, diff)
	if err != nil {
		return api.QuizQuestion{}, err
	}
	now := s.nowMilli(in.Now)
	var updated quizQuestionDoc
	err = col.FindOneAndUpdate(
		ctx,
		bson.M{"questionId": qID},
		bson.M{"$set": bson.M{
			"category":     cat,
			"prompt":       prompt,
			"options":      opts,
			"correctIndex": correctIdx,
			"difficulty":   diff,
			"active":       active,
			"updatedAt":    now,
		}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.QuizQuestion{}, api.ErrQuizQuestionNotFound
	}
	if err != nil {
		return api.QuizQuestion{}, err
	}
	return toQuizQuestion(updated), nil
}

// DeleteQuizQuestion removes a quiz bank question by ID.
func (s *GrowthStore) DeleteQuizQuestion(ctx context.Context, questionID string) error {
	qID := strings.TrimSpace(questionID)
	if qID == "" {
		return api.ErrQuizQuestionNotFound
	}
	col, err := s.colPrimary(colQuizQuestions)
	if err != nil {
		return err
	}
	res, err := col.DeleteOne(ctx, bson.M{"questionId": qID})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return api.ErrQuizQuestionNotFound
	}
	return nil
}
