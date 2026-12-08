package store

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/ranking"
)

func noAcceptedAnswerFilter() datastore.Filter {
	return datastore.Or(
		datastore.Eq("acceptedAnswerId", ""),
		datastore.Eq("acceptedAnswerId", nil),
	)
}

// CreateAnswer creates one user's single active answer for a question, inserts
// immutable revision #1, increments question.answerCount, and binds qa-image assets.
func (s *QAStore) CreateAnswer(ctx context.Context, in api.CreateAnswerInput) (api.Answer, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.Answer{}, err
	}
	now := s.nowMillis(in.Now)
	answerID, err := s.NewID(now)
	if err != nil {
		return api.Answer{}, err
	}
	imageKeys := cleanStrings(in.ImageKeys)
	if err := s.syncEntityImages(ctx, in.AuthorAccountID, "answer", answerID, nil, imageKeys); err != nil {
		return api.Answer{}, err
	}

	var created api.Answer
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		qCol := ds.Collection(questionsCollection)
		var qDoc questionDoc
		if err := qCol.FindOne(txCtx, datastore.Eq("questionId", strings.TrimSpace(in.QuestionID)), datastore.FindOneOptions{}, &qDoc); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrQuestionNotFound
			}
			return err
		}
		if qDoc.Status == api.QuestionStatusDeleted || qDoc.Status == api.QuestionStatusClosed {
			return api.ErrQuestionClosed
		}

		aDoc := answerDoc{
			AnswerID:             answerID,
			QuestionID:           qDoc.QuestionID,
			AuthorAccountID:      in.AuthorAccountID,
			AuthorUID:            in.AuthorUID,
			BodyMarkdown:         in.BodyMarkdown,
			BodyHTML:             in.BodyHTML,
			ImageKeys:            imageKeys,
			CurrentRevision:      1,
			Upvotes:              0,
			Downvotes:            0,
			NetVotes:             0,
			WeightedScore:        ranking.WeightedAnswerScore(0, 0, false),
			Accepted:             false,
			Collapsed:            false,
			CollapsedByModerator: false,
			Status:               api.AnswerStatusActive,
			CreatedAt:            now,
			UpdatedAt:            now,
		}
		if err := ds.Collection(answersCollection).InsertOne(txCtx, aDoc); err != nil {
			if errors.Is(err, datastore.ErrDuplicateKey) {
				return api.ErrAnswerAlreadyExists
			}
			return err
		}

		revDoc := answerRevisionDoc{
			AnswerID:        answerID,
			QuestionID:      qDoc.QuestionID,
			RevisionNumber:  1,
			BodyMarkdown:    in.BodyMarkdown,
			BodyHTML:        in.BodyHTML,
			ImageKeys:       imageKeys,
			ChangeSummary:   strings.TrimSpace(in.ChangeSummary),
			EditorAccountID: in.AuthorAccountID,
			EditorUID:       in.AuthorUID,
			CreatedAt:       now,
		}
		if err := ds.Collection(answerRevisionsCollection).InsertOne(txCtx, revDoc); err != nil {
			return err
		}

		nextCount := qDoc.AnswerCount + 1
		nextHot := ranking.QuestionHotScore(nextCount, qDoc.ViewCount, qDoc.BountyCoins, qDoc.CreatedAt)
		if _, err := qCol.UpdateOne(
			txCtx,
			datastore.Eq("questionId", qDoc.QuestionID),
			datastore.NewMutation().
				Inc("answerCount", int64(1)).
				Set("hotScore", nextHot).
				Set("updatedAt", now),
			false,
		); err != nil {
			return err
		}
		created = toAnswer(aDoc)
		return nil
	})
	if err != nil {
		// Compensate attached asset references if transaction aborted.
		_ = s.syncEntityImages(ctx, in.AuthorAccountID, "answer", answerID, imageKeys, nil)
		return api.Answer{}, err
	}
	return created, nil
}

// GetAnswer retrieves one answer by answerId.
func (s *QAStore) GetAnswer(ctx context.Context, answerID string) (api.Answer, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.Answer{}, err
	}
	var doc answerDoc
	err = ds.Collection(answersCollection).FindOne(ctx, datastore.Eq("answerId", strings.TrimSpace(answerID)), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Answer{}, api.ErrAnswerNotFound
	}
	if err != nil {
		return api.Answer{}, err
	}
	return toAnswer(doc), nil
}

// BatchGetAnswers fetches multiple answers keyed by answerId.
func (s *QAStore) BatchGetAnswers(ctx context.Context, ids []string) (map[string]api.Answer, error) {
	ds, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	clean := cleanStrings(ids)
	out := make(map[string]api.Answer, len(clean))
	if len(clean) == 0 {
		return out, nil
	}
	var rows []answerDoc
	if err := ds.Collection(answersCollection).Find(ctx, datastore.In("answerId", clean), datastore.FindOptions{}, &rows); err != nil {
		return nil, err
	}
	for _, doc := range rows {
		out[doc.AnswerID] = toAnswer(doc)
	}
	return out, nil
}

// ListAnswers returns active answers for a question with weighted/latest/votes ordering and collapse filtering.
func (s *QAStore) ListAnswers(ctx context.Context, q api.ListAnswersQuery) ([]api.Answer, int64, error) {
	ds, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}
	page := max(q.Page, 1)
	pageSize := q.PageSize
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	parts := []datastore.Filter{
		datastore.Eq("questionId", strings.TrimSpace(q.QuestionID)),
		datastore.Eq("status", api.AnswerStatusActive),
	}
	if !q.IncludeCollapsed {
		parts = append(parts, datastore.Eq("collapsed", false))
	}
	filter := datastore.And(parts...)

	col := ds.Collection(answersCollection)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Answer{}, 0, nil
	}

	var sortFields []datastore.SortField
	switch q.Sort {
	case api.AnswerSortLatest:
		sortFields = []datastore.SortField{datastore.Desc("accepted"), datastore.Desc("createdAt"), datastore.Desc("answerId")}
	case api.AnswerSortVotes:
		sortFields = []datastore.SortField{datastore.Desc("accepted"), datastore.Desc("netVotes"), datastore.Asc("createdAt"), datastore.Asc("answerId")}
	default:
		sortFields = []datastore.SortField{
			datastore.Desc("accepted"),
			datastore.Asc("collapsed"),
			datastore.Desc("weightedScore"),
			datastore.Asc("createdAt"),
			datastore.Asc("answerId"),
		}
	}

	var rows []answerDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  sortFields,
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &rows); err != nil {
		return nil, 0, err
	}

	items := make([]api.Answer, 0, len(rows))
	for _, doc := range rows {
		items = append(items, toAnswer(doc))
	}
	return items, total, nil
}

// UpdateAnswer edits an active answer and atomically appends a new immutable revision snapshot.
func (s *QAStore) UpdateAnswer(ctx context.Context, in api.UpdateAnswerInput) (api.Answer, api.AnswerRevision, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.Answer{}, api.AnswerRevision{}, err
	}

	// Pre-check current image keys outside transaction for asset reference ownership verification.
	curAns, err := s.GetAnswer(ctx, in.AnswerID)
	if err != nil {
		return api.Answer{}, api.AnswerRevision{}, err
	}
	if curAns.Status != api.AnswerStatusActive {
		return api.Answer{}, api.AnswerRevision{}, api.ErrAnswerNotFound
	}
	nextKeys := curAns.ImageKeys
	if in.ImageKeysSet {
		nextKeys = cleanStrings(in.ImageKeys)
		if err := s.syncEntityImages(ctx, curAns.AuthorAccountID, "answer", curAns.AnswerID, curAns.ImageKeys, nextKeys); err != nil {
			return api.Answer{}, api.AnswerRevision{}, err
		}
	}

	now := s.nowMillis(in.Now)
	var updatedAns api.Answer
	var createdRev api.AnswerRevision

	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		aCol := ds.Collection(answersCollection)
		var doc answerDoc
		if err := aCol.FindOne(txCtx, datastore.And(datastore.Eq("answerId", curAns.AnswerID), datastore.Eq("status", api.AnswerStatusActive)), datastore.FindOneOptions{}, &doc); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrAnswerNotFound
			}
			return err
		}
		nextRev := doc.CurrentRevision + 1
		var after answerDoc
		err := aCol.FindOneAndUpdate(
			txCtx,
			datastore.And(
				datastore.Eq("answerId", doc.AnswerID),
				datastore.Eq("status", api.AnswerStatusActive),
				datastore.Eq("currentRevision", doc.CurrentRevision),
			),
			datastore.NewMutation().
				Set("bodyMarkdown", in.BodyMarkdown).
				Set("bodyHtml", in.BodyHTML).
				Set("imageKeys", nextKeys).
				Set("currentRevision", nextRev).
				Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&after,
		)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrConflict
		}
		if err != nil {
			return err
		}

		revDoc := answerRevisionDoc{
			AnswerID:        doc.AnswerID,
			QuestionID:      doc.QuestionID,
			RevisionNumber:  nextRev,
			BodyMarkdown:    in.BodyMarkdown,
			BodyHTML:        in.BodyHTML,
			ImageKeys:       nextKeys,
			ChangeSummary:   strings.TrimSpace(in.ChangeSummary),
			EditorAccountID: in.EditorAccountID,
			EditorUID:       in.EditorUID,
			CreatedAt:       now,
		}
		if err := ds.Collection(answerRevisionsCollection).InsertOne(txCtx, revDoc); err != nil {
			return err
		}

		updatedAns = toAnswer(after)
		createdRev = toAnswerRevision(revDoc)
		return nil
	})
	if err != nil {
		return api.Answer{}, api.AnswerRevision{}, err
	}
	return updatedAns, createdRev, nil
}

// DeleteAnswer soft-deletes a non-accepted active answer and decrements the parent question's answerCount.
func (s *QAStore) DeleteAnswer(ctx context.Context, answerID string, now int64) error {
	ds, err := s.requireStore()
	if err != nil {
		return err
	}
	ts := s.nowMillis(now)
	var oldAns answerDoc

	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		aCol := ds.Collection(answersCollection)
		if err := aCol.FindOne(txCtx, datastore.And(datastore.Eq("answerId", strings.TrimSpace(answerID)), datastore.Eq("status", api.AnswerStatusActive)), datastore.FindOneOptions{}, &oldAns); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrAnswerNotFound
			}
			return err
		}
		if oldAns.Accepted {
			return api.ErrCannotDeleteAccepted
		}
		res, err := aCol.UpdateOne(
			txCtx,
			datastore.And(
				datastore.Eq("answerId", oldAns.AnswerID),
				datastore.Eq("status", api.AnswerStatusActive),
				datastore.Eq("accepted", false),
			),
			datastore.NewMutation().Set("status", api.AnswerStatusDeleted).Set("updatedAt", ts),
			false,
		)
		if err != nil {
			return err
		}
		if res.Matched == 0 {
			return api.ErrCannotDeleteAccepted
		}

		qCol := ds.Collection(questionsCollection)
		var qDoc questionDoc
		if err := qCol.FindOne(txCtx, datastore.Eq("questionId", oldAns.QuestionID), datastore.FindOneOptions{}, &qDoc); err == nil {
			nextCount := max(int64(0), qDoc.AnswerCount-1)
			nextHot := ranking.QuestionHotScore(nextCount, qDoc.ViewCount, qDoc.BountyCoins, qDoc.CreatedAt)
			if _, err := qCol.UpdateOne(
				txCtx,
				datastore.Eq("questionId", qDoc.QuestionID),
				datastore.NewMutation().Set("answerCount", nextCount).Set("hotScore", nextHot).Set("updatedAt", ts),
				false,
			); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	_ = s.syncEntityImages(ctx, oldAns.AuthorAccountID, "answer", oldAns.AnswerID, oldAns.ImageKeys, nil)
	return nil
}

// ListAnswerRevisions returns immutable revision snapshots for an answer in descending revision order.
func (s *QAStore) ListAnswerRevisions(ctx context.Context, answerID string, page, pageSize int) ([]api.AnswerRevision, int64, error) {
	ds, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	col := ds.Collection(answerRevisionsCollection)
	filter := datastore.Eq("answerId", strings.TrimSpace(answerID))
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.AnswerRevision{}, 0, nil
	}
	var rows []answerRevisionDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("revisionNumber")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &rows); err != nil {
		return nil, 0, err
	}
	items := make([]api.AnswerRevision, 0, len(rows))
	for _, doc := range rows {
		items = append(items, toAnswerRevision(doc))
	}
	return items, total, nil
}

// VoteAnswer upserts or removes a user's vote (+1/-1/0) on an active answer, recalculating
// Wilson weightedScore and automatic low-quality collapse while preserving moderator collapse.
func (s *QAStore) VoteAnswer(ctx context.Context, in api.VoteAnswerInput) (api.VoteAnswerOutcome, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.VoteAnswerOutcome{}, err
	}
	if in.Value != -1 && in.Value != 0 && in.Value != 1 {
		return api.VoteAnswerOutcome{}, api.ErrInvalidVote
	}
	if strings.TrimSpace(in.AccountID) == "" {
		return api.VoteAnswerOutcome{}, api.ErrInvalidInput
	}

	now := s.nowMillis(in.Now)
	var outcome api.VoteAnswerOutcome

	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		aCol := ds.Collection(answersCollection)
		var aDoc answerDoc
		if err := aCol.FindOne(txCtx, datastore.And(datastore.Eq("answerId", strings.TrimSpace(in.AnswerID)), datastore.Eq("status", api.AnswerStatusActive)), datastore.FindOneOptions{}, &aDoc); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrAnswerNotFound
			}
			return err
		}

		vCol := ds.Collection(answerVotesCollection)
		voteFilter := datastore.And(datastore.Eq("answerId", aDoc.AnswerID), datastore.Eq("accountId", in.AccountID))
		var existing answerVoteDoc
		oldVal := 0
		findErr := vCol.FindOne(txCtx, voteFilter, datastore.FindOneOptions{}, &existing)
		if findErr == nil {
			oldVal = existing.Value
		} else if !errors.Is(findErr, datastore.ErrNotFound) {
			return findErr
		}

		if oldVal == in.Value {
			outcome = api.VoteAnswerOutcome{Answer: toAnswer(aDoc), ViewerVote: oldVal}
			return nil
		}

		if in.Value == 0 {
			if _, err := vCol.DeleteOne(txCtx, voteFilter); err != nil {
				return err
			}
		} else if oldVal == 0 {
			if err := vCol.InsertOne(txCtx, answerVoteDoc{
				AnswerID:   aDoc.AnswerID,
				QuestionID: aDoc.QuestionID,
				AccountID:  in.AccountID,
				Value:      in.Value,
				CreatedAt:  now,
				UpdatedAt:  now,
			}); err != nil {
				return err
			}
		} else {
			if _, err := vCol.UpdateOne(
				txCtx,
				voteFilter,
				datastore.NewMutation().Set("value", in.Value).Set("updatedAt", now),
				false,
			); err != nil {
				return err
			}
		}

		nextUp := aDoc.Upvotes
		nextDown := aDoc.Downvotes
		if oldVal == 1 {
			nextUp--
		} else if oldVal == -1 {
			nextDown--
		}
		if in.Value == 1 {
			nextUp++
		} else if in.Value == -1 {
			nextDown++
		}
		if nextUp < 0 {
			nextUp = 0
		}
		if nextDown < 0 {
			nextDown = 0
		}
		nextNet := nextUp - nextDown
		nextScore := ranking.WeightedAnswerScore(nextUp, nextDown, aDoc.Accepted)

		nextCollapsed := aDoc.Collapsed
		nextReason := aDoc.CollapseReason
		if !aDoc.CollapsedByModerator {
			if ranking.ShouldAutoCollapse(nextUp, nextDown, in.LowQualityMinDownvotes, in.LowQualityDownvoteRatio) {
				nextCollapsed = true
				nextReason = api.CollapseReasonLowQualityRatio
			} else if aDoc.Collapsed && aDoc.CollapseReason == api.CollapseReasonLowQualityRatio {
				nextCollapsed = false
				nextReason = ""
			}
		}

		var after answerDoc
		if err := aCol.FindOneAndUpdate(
			txCtx,
			datastore.And(datastore.Eq("answerId", aDoc.AnswerID), datastore.Eq("status", api.AnswerStatusActive)),
			datastore.NewMutation().
				Set("upvotes", nextUp).
				Set("downvotes", nextDown).
				Set("netVotes", nextNet).
				Set("weightedScore", nextScore).
				Set("collapsed", nextCollapsed).
				Set("collapseReason", nextReason).
				Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&after,
		); err != nil {
			return err
		}
		outcome = api.VoteAnswerOutcome{Answer: toAnswer(after), ViewerVote: in.Value}
		return nil
	})
	if err != nil {
		return api.VoteAnswerOutcome{}, err
	}
	return outcome, nil
}

// BatchGetViewerVotes returns a viewer's votes (+1 or -1) keyed by answerId.
func (s *QAStore) BatchGetViewerVotes(ctx context.Context, accountID string, answerIDs []string) (map[string]int, error) {
	ds, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	out := map[string]int{}
	clean := cleanStrings(answerIDs)
	if strings.TrimSpace(accountID) == "" || len(clean) == 0 {
		return out, nil
	}
	var rows []answerVoteDoc
	if err := ds.Collection(answerVotesCollection).Find(
		ctx,
		datastore.And(datastore.Eq("accountId", accountID), datastore.In("answerId", clean)),
		datastore.FindOptions{},
		&rows,
	); err != nil {
		return nil, err
	}
	for _, doc := range rows {
		out[doc.AnswerID] = doc.Value
	}
	return out, nil
}

// SetAnswerCollapse applies or clears moderator manual collapse state on an active answer.
func (s *QAStore) SetAnswerCollapse(ctx context.Context, in api.SetAnswerCollapseInput) (api.Answer, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.Answer{}, err
	}
	now := s.nowMillis(in.Now)
	mut := datastore.NewMutation().Set("updatedAt", now)
	if in.Collapsed {
		reason := strings.TrimSpace(in.Reason)
		if reason == "" {
			reason = api.CollapseReasonModerator
		}
		mut = mut.
			Set("collapsed", true).
			Set("collapsedByModerator", true).
			Set("collapseReason", reason).
			Set("collapsedByAccountId", in.ModeratorAccountID)
	} else {
		mut = mut.
			Set("collapsed", false).
			Set("collapsedByModerator", false).
			Set("collapseReason", "").
			Set("collapsedByAccountId", "")
	}
	var after answerDoc
	err = ds.Collection(answersCollection).FindOneAndUpdate(
		ctx,
		datastore.And(datastore.Eq("answerId", strings.TrimSpace(in.AnswerID)), datastore.Eq("status", api.AnswerStatusActive)),
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&after,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Answer{}, api.ErrAnswerNotFound
	}
	if err != nil {
		return api.Answer{}, err
	}
	return toAnswer(after), nil
}

// AcceptAnswer atomically transitions an open question to resolved with acceptedAnswerId
// and pins the accepted answer with boosted weightedScore.
func (s *QAStore) AcceptAnswer(ctx context.Context, in api.AcceptAnswerInput) (api.Question, api.Answer, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.Question{}, api.Answer{}, err
	}
	now := s.nowMillis(in.Now)
	var updatedQ api.Question
	var updatedA api.Answer

	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		qCol := ds.Collection(questionsCollection)
		var qDoc questionDoc
		if err := qCol.FindOne(txCtx, datastore.Eq("questionId", strings.TrimSpace(in.QuestionID)), datastore.FindOneOptions{}, &qDoc); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrQuestionNotFound
			}
			return err
		}
		if qDoc.AcceptedAnswerID != "" || qDoc.Status == api.QuestionStatusResolved {
			return api.ErrQuestionAlreadyResolved
		}
		if qDoc.Status != api.QuestionStatusOpen {
			return api.ErrQuestionClosed
		}

		aCol := ds.Collection(answersCollection)
		var aDoc answerDoc
		if err := aCol.FindOne(txCtx, datastore.And(
			datastore.Eq("answerId", strings.TrimSpace(in.AnswerID)),
			datastore.Eq("questionId", qDoc.QuestionID),
			datastore.Eq("status", api.AnswerStatusActive),
		), datastore.FindOneOptions{}, &aDoc); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrAnswerNotFound
			}
			return err
		}
		if aDoc.AuthorAccountID == qDoc.AuthorAccountID {
			return api.ErrCannotAcceptOwnAnswer
		}

		qMut := datastore.NewMutation().
			Set("acceptedAnswerId", aDoc.AnswerID).
			Set("status", api.QuestionStatusResolved).
			Set("updatedAt", now)
		if in.BountyStatus != "" {
			qMut = qMut.Set("bountyStatus", in.BountyStatus)
		}
		if len(in.BountyPayouts) > 0 {
			qMut = qMut.Set("bountyPayouts", toBountyPayoutDocs(in.BountyPayouts))
		}

		var afterQ questionDoc
		err := qCol.FindOneAndUpdate(
			txCtx,
			datastore.And(
				datastore.Eq("questionId", qDoc.QuestionID),
				datastore.Eq("status", api.QuestionStatusOpen),
				noAcceptedAnswerFilter(),
			),
			qMut,
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&afterQ,
		)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrQuestionAlreadyResolved
		}
		if err != nil {
			return err
		}

		nextScore := ranking.WeightedAnswerScore(aDoc.Upvotes, aDoc.Downvotes, true)
		var afterA answerDoc
		err = aCol.FindOneAndUpdate(
			txCtx,
			datastore.And(datastore.Eq("answerId", aDoc.AnswerID), datastore.Eq("status", api.AnswerStatusActive)),
			datastore.NewMutation().
				Set("accepted", true).
				Set("weightedScore", nextScore).
				Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&afterA,
		)
		if err != nil {
			return err
		}

		updatedQ = toQuestion(afterQ)
		updatedA = toAnswer(afterA)
		return nil
	})
	if err != nil {
		return api.Question{}, api.Answer{}, err
	}
	return updatedQ, updatedA, nil
}

// ListExpiredHeldBountyIDs returns bounded question IDs whose held bounties have reached expiry without acceptance.
func (s *QAStore) ListExpiredHeldBountyIDs(ctx context.Context, now int64, limit int) ([]string, error) {
	ds, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	var rows []struct {
		QuestionID string `store:"questionId"`
	}
	if err := ds.Collection(questionsCollection).Find(
		ctx,
		datastore.And(
			datastore.Eq("bountyStatus", api.BountyStatusHeld),
			datastore.Gt("bountyExpiresAt", int64(0)),
			datastore.Lte("bountyExpiresAt", now),
			noAcceptedAnswerFilter(),
			datastore.Ne("status", api.QuestionStatusDeleted),
		),
		datastore.FindOptions{
			Sort:       []datastore.SortField{datastore.Asc("bountyExpiresAt"), datastore.Asc("questionId")},
			Limit:      int64(limit),
			Projection: []string{"questionId"},
		},
		&rows,
	); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.QuestionID != "" {
			ids = append(ids, row.QuestionID)
		}
	}
	return ids, nil
}

// ListEligibleBountyAnswers lists all non-deleted, non-collapsed, non-self answers with netVotes > 0.
func (s *QAStore) ListEligibleBountyAnswers(ctx context.Context, questionID, excludeAuthorAccountID string) ([]api.Answer, error) {
	ds, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	parts := []datastore.Filter{
		datastore.Eq("questionId", strings.TrimSpace(questionID)),
		datastore.Eq("status", api.AnswerStatusActive),
		datastore.Eq("collapsed", false),
		datastore.Gt("netVotes", int64(0)),
	}
	if exclude := strings.TrimSpace(excludeAuthorAccountID); exclude != "" {
		parts = append(parts, datastore.Ne("authorAccountId", exclude))
	}
	var rows []answerDoc
	if err := ds.Collection(answersCollection).Find(
		ctx,
		datastore.And(parts...),
		datastore.FindOptions{
			Sort: []datastore.SortField{datastore.Desc("netVotes"), datastore.Asc("createdAt"), datastore.Asc("answerId")},
		},
		&rows,
	); err != nil {
		return nil, err
	}
	items := make([]api.Answer, 0, len(rows))
	for _, doc := range rows {
		items = append(items, toAnswer(doc))
	}
	return items, nil
}

// FinalizeExpiredBounty conditionally records timeout settlement or refund on a still-held bounty question.
func (s *QAStore) FinalizeExpiredBounty(ctx context.Context, in api.FinalizeExpiredBountyInput) (api.Question, bool, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.Question{}, false, err
	}
	now := s.nowMillis(in.Now)
	var after questionDoc
	err = ds.Collection(questionsCollection).FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("questionId", strings.TrimSpace(in.QuestionID)),
			datastore.Eq("bountyStatus", api.BountyStatusHeld),
			noAcceptedAnswerFilter(),
		),
		datastore.NewMutation().
			Set("bountyStatus", in.BountyStatus).
			Set("bountyPayouts", toBountyPayoutDocs(in.BountyPayouts)).
			Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&after,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Question{}, false, nil
	}
	if err != nil {
		return api.Question{}, false, err
	}
	return toQuestion(after), true, nil
}
