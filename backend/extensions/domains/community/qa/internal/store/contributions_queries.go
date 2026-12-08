package store

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/api"
)

func firstImage(keys []string) string {
	for _, k := range keys {
		if k != "" {
			return k
		}
	}
	return ""
}

func summarizeText(body string, maxRunes int) string {
	trimmed := strings.TrimSpace(body)
	runes := []rune(trimmed)
	if len(runes) <= maxRunes {
		return trimmed
	}
	return string(runes[:maxRunes])
}

func buildSpaceFilter(q api.SpaceQuestionsQuery) datastore.Filter {
	and := []datastore.Filter{
		datastore.Eq("authorAccountId", q.AuthorAccountID),
		datastore.Ne("status", api.QuestionStatusDeleted),
	}
	if q.MinCreatedAt > 0 {
		and = append(and, datastore.Gte("createdAt", q.MinCreatedAt))
	}
	if kw := strings.TrimSpace(q.Query); kw != "" {
		and = append(and, datastore.Or(
			datastore.Contains("title", kw, true),
			datastore.Contains("bodyMarkdown", kw, true),
		))
	}
	if q.CursorTime > 0 && q.CursorID != "" {
		and = append(and, datastore.Or(
			datastore.Lt("createdAt", q.CursorTime),
			datastore.And(datastore.Eq("createdAt", q.CursorTime), datastore.Lt("questionId", q.CursorID)),
		))
	}
	return datastore.And(and...)
}

// ListSpaceQuestions serves space.works@1 for Kind "question".
func (s *QAStore) ListSpaceQuestions(ctx context.Context, q api.SpaceQuestionsQuery) ([]api.Question, bool, error) {
	ds, err := s.requireStore()
	if err != nil {
		return nil, false, err
	}
	limit := q.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	sortFields := []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("questionId")}
	if q.Sort == "popular" {
		sortFields = []datastore.SortField{datastore.Desc("answerCount"), datastore.Desc("createdAt"), datastore.Desc("questionId")}
	}
	var docs []questionDoc
	if err := ds.Collection(questionsCollection).Find(
		ctx,
		buildSpaceFilter(q),
		datastore.FindOptions{Sort: sortFields, Limit: int64(limit + 1)},
		&docs,
	); err != nil {
		return nil, false, err
	}
	hasMore := len(docs) > limit
	if hasMore {
		docs = docs[:limit]
	}
	items := make([]api.Question, 0, len(docs))
	for _, doc := range docs {
		items = append(items, toQuestion(doc))
	}
	return items, hasMore, nil
}

// CountSpaceQuestions counts non-deleted questions authored by one account for space.works@1.
func (s *QAStore) CountSpaceQuestions(ctx context.Context, q api.SpaceQuestionsQuery) (int64, error) {
	ds, err := s.requireStore()
	if err != nil {
		return 0, err
	}
	q.CursorTime = 0
	q.CursorID = ""
	return ds.Collection(questionsCollection).Count(ctx, buildSpaceFilter(q))
}

// ListFeedQuestions serves feed.sources@1 for Kind "question".
func (s *QAStore) ListFeedQuestions(ctx context.Context, q content.FeedQuery) ([]content.FeedItem, bool, error) {
	ds, err := s.requireStore()
	if err != nil {
		return nil, false, err
	}
	authors := cleanStrings(q.AuthorAccountIDs)
	if len(authors) == 0 {
		return []content.FeedItem{}, false, nil
	}
	limit := q.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	and := []datastore.Filter{
		datastore.In("authorAccountId", authors),
		datastore.Ne("status", api.QuestionStatusDeleted),
	}
	if q.HasCursor && q.BeforeCreatedAt > 0 {
		and = append(and, datastore.Or(
			datastore.Lt("createdAt", q.BeforeCreatedAt),
			datastore.And(datastore.Eq("createdAt", q.BeforeCreatedAt), datastore.Lt("questionId", q.BeforeID)),
		))
	}
	var docs []questionDoc
	if err := ds.Collection(questionsCollection).Find(
		ctx,
		datastore.And(and...),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("questionId")},
			Limit: int64(limit + 1),
		},
		&docs,
	); err != nil {
		return nil, false, err
	}
	hasMore := len(docs) > limit
	if hasMore {
		docs = docs[:limit]
	}
	items := make([]content.FeedItem, 0, len(docs))
	for _, doc := range docs {
		items = append(items, content.FeedItem{
			Kind:            "question",
			ID:              doc.QuestionID,
			Title:           doc.Title,
			Summary:         summarizeText(doc.BodyMarkdown, 200),
			CoverURL:        firstImage(doc.ImageKeys),
			AuthorAccountID: doc.AuthorAccountID,
			AuthorUID:       doc.AuthorUID,
			Tags:            doc.Topics,
			CreatedAt:       doc.CreatedAt,
			Extra: map[string]any{
				"status":       doc.Status,
				"bountyCoins":  doc.BountyCoins,
				"bountyStatus": doc.BountyStatus,
				"answerCount":  doc.AnswerCount,
			},
		})
	}
	return items, hasMore, nil
}

// SearchLocalQA serves passive fallback search (search.sources@1, kind "qa").
func (s *QAStore) SearchLocalQA(ctx context.Context, q content.SearchFallbackQuery) ([]content.SearchItem, error) {
	ds, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	limit := q.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	and := []datastore.Filter{
		datastore.Ne("status", api.QuestionStatusDeleted),
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		and = append(and, datastore.Or(
			datastore.Contains("title", kw, true),
			datastore.Contains("bodyMarkdown", kw, true),
			datastore.Contains("topics", kw, true),
		))
	}
	if q.AuthorUID != nil && *q.AuthorUID > 0 {
		and = append(and, datastore.Eq("authorUid", *q.AuthorUID))
	}
	if q.PublishedFrom != nil {
		and = append(and, datastore.Gte("createdAt", *q.PublishedFrom))
	}
	if q.PublishedTo != nil {
		and = append(and, datastore.Lte("createdAt", *q.PublishedTo))
	}

	sortFields := []datastore.SortField{datastore.Desc("hotScore"), datastore.Desc("createdAt")}
	switch q.SortBy {
	case "latest", "newest":
		sortFields = []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("questionId")}
	case "views":
		sortFields = []datastore.SortField{datastore.Desc("viewCount"), datastore.Desc("createdAt")}
	}

	var docs []questionDoc
	if err := ds.Collection(questionsCollection).Find(
		ctx,
		datastore.And(and...),
		datastore.FindOptions{Sort: sortFields, Limit: int64(limit)},
		&docs,
	); err != nil {
		return nil, err
	}
	items := make([]content.SearchItem, 0, len(docs))
	for _, doc := range docs {
		items = append(items, content.SearchItem{
			Kind:            "qa",
			ID:              doc.QuestionID,
			Title:           doc.Title,
			Snippet:         summarizeText(doc.BodyMarkdown, 200),
			CoverURL:        firstImage(doc.ImageKeys),
			AuthorAccountID: doc.AuthorAccountID,
			AuthorUID:       doc.AuthorUID,
			Tags:            doc.Topics,
			Views:           doc.ViewCount,
			PublishedAt:     doc.CreatedAt,
			Score:           doc.HotScore,
		})
	}
	return items, nil
}

// ListQuestionsByTagIDs serves tags.content-sources@1 for Kind "question".
func (s *QAStore) ListQuestionsByTagIDs(ctx context.Context, q content.TagContentQuery) ([]content.TagWorkItem, bool, error) {
	ds, err := s.requireStore()
	if err != nil {
		return nil, false, err
	}
	tagIDs := cleanInt64s(q.TagIDs)
	if len(tagIDs) == 0 {
		return []content.TagWorkItem{}, false, nil
	}
	limit := q.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	and := []datastore.Filter{
		datastore.Ne("status", api.QuestionStatusDeleted),
		datastore.In("tagIds", tagIDs),
	}
	if blockedTags := cleanInt64s(q.BlockedTagIDs); len(blockedTags) > 0 {
		and = append(and, datastore.Nin("tagIds", blockedTags))
	}
	if blockedAuthors := cleanStrings(q.BlockedAuthors); len(blockedAuthors) > 0 {
		and = append(and, datastore.Nin("authorAccountId", blockedAuthors))
	}
	if q.HasCursor && q.BeforeTime > 0 {
		and = append(and, datastore.Or(
			datastore.Lt("createdAt", q.BeforeTime),
			datastore.And(datastore.Eq("createdAt", q.BeforeTime), datastore.Lt("questionId", q.BeforeID)),
		))
	}

	sortFields := []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("questionId")}
	if q.Sort == "hot" {
		sortFields = []datastore.SortField{datastore.Desc("hotScore"), datastore.Desc("createdAt"), datastore.Desc("questionId")}
	}

	var docs []questionDoc
	if err := ds.Collection(questionsCollection).Find(
		ctx,
		datastore.And(and...),
		datastore.FindOptions{Sort: sortFields, Limit: int64(limit + 1)},
		&docs,
	); err != nil {
		return nil, false, err
	}
	hasMore := len(docs) > limit
	if hasMore {
		docs = docs[:limit]
	}
	items := make([]content.TagWorkItem, 0, len(docs))
	for _, doc := range docs {
		items = append(items, content.TagWorkItem{
			Kind:            "question",
			ID:              doc.QuestionID,
			Title:           doc.Title,
			Summary:         summarizeText(doc.BodyMarkdown, 200),
			CoverURL:        firstImage(doc.ImageKeys),
			AuthorAccountID: doc.AuthorAccountID,
			AuthorUID:       doc.AuthorUID,
			TagIDs:          doc.TagIDs,
			Popularity:      doc.AnswerCount + doc.ViewCount,
			PublishedAt:     doc.CreatedAt,
		})
	}
	return items, hasMore, nil
}

// CountQuestionsByTagIDs counts non-deleted questions matching any tagId for tags.content-sources@1.
func (s *QAStore) CountQuestionsByTagIDs(ctx context.Context, tagIDs []int64) (int64, error) {
	ds, err := s.requireStore()
	if err != nil {
		return 0, err
	}
	clean := cleanInt64s(tagIDs)
	if len(clean) == 0 {
		return 0, nil
	}
	return ds.Collection(questionsCollection).Count(ctx, datastore.And(
		datastore.Ne("status", api.QuestionStatusDeleted),
		datastore.In("tagIds", clean),
	))
}

// ModerationSnapshotQuestion captures an immutable preview of a question for moderation.targets@1.
func (s *QAStore) ModerationSnapshotQuestion(ctx context.Context, questionID string) (content.ModerationSnapshot, bool, error) {
	q, err := s.GetQuestion(ctx, questionID)
	if errors.Is(err, api.ErrQuestionNotFound) {
		return content.ModerationSnapshot{}, false, nil
	}
	if err != nil {
		return content.ModerationSnapshot{}, false, err
	}
	return content.ModerationSnapshot{
		TargetType:      api.TargetKindQuestion,
		TargetID:        q.QuestionID,
		AuthorAccountID: q.AuthorAccountID,
		AuthorUID:       q.AuthorUID,
		Title:           q.Title,
		Body:            q.BodyMarkdown,
		MediaKeys:       q.ImageKeys,
		Status:          q.Status,
		CreatedAt:       q.CreatedAt,
	}, true, nil
}

// ModerationRemoveQuestion soft-removes a reported question while recording its prior status for appeal restoration.
func (s *QAStore) ModerationRemoveQuestion(ctx context.Context, questionID, _ string, _ string, now int64) error {
	ds, err := s.requireStore()
	if err != nil {
		return err
	}
	col := ds.Collection(questionsCollection)
	id := strings.TrimSpace(questionID)
	for {
		var cur questionDoc
		err = col.FindOne(ctx, datastore.Eq("questionId", id), datastore.FindOneOptions{}, &cur)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrQuestionNotFound
		}
		if err != nil || cur.Status == api.QuestionStatusDeleted {
			return err
		}
		prior := cur.Status
		if prior == "" {
			prior = api.QuestionStatusOpen
		}
		filter := datastore.And(datastore.Eq("questionId", id), datastore.Eq("status", cur.Status))
		mut := datastore.NewMutation().Set("status", api.QuestionStatusDeleted).Set("priorStatus", prior).Set("updatedAt", s.nowMillis(now))
		if cur.BountyStatus == api.BountyStatusHeld && cur.BountyDecisionKey == "" {
			filter = datastore.And(filter, datastore.Eq("bountyStatus", api.BountyStatusHeld), datastore.Exists("bountyDecisionKey", false))
			mut = mut.Set("bountyDecisionKey", api.BountyRefundIdempotencyKey(id))
		}
		res, err := col.UpdateOne(ctx, filter, mut, false)
		if err != nil || res.Matched > 0 {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
}

// ModerationRestoreQuestion restores a previously moderation-removed question.
func (s *QAStore) ModerationRestoreQuestion(ctx context.Context, questionID, _ string, _ string, now int64) error {
	ds, err := s.requireStore()
	if err != nil {
		return err
	}
	col := ds.Collection(questionsCollection)
	id := strings.TrimSpace(questionID)
	refundKey := api.BountyRefundIdempotencyKey(id)
	for {
		var cur questionDoc
		err = col.FindOne(ctx, datastore.Eq("questionId", id), datastore.FindOneOptions{}, &cur)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrQuestionNotFound
		}
		if err != nil {
			return err
		}
		nextStatus := cur.PriorStatus
		if nextStatus == "" || nextStatus == api.QuestionStatusDeleted {
			if cur.AcceptedAnswerID != "" {
				nextStatus = api.QuestionStatusResolved
			} else {
				nextStatus = api.QuestionStatusOpen
			}
		}
		filter := datastore.And(
			datastore.Eq("questionId", cur.QuestionID),
			datastore.Eq("status", cur.Status),
			datastore.Eq("bountyStatus", cur.BountyStatus),
		)
		mut := datastore.NewMutation().
			Set("status", nextStatus).
			Set("updatedAt", s.nowMillis(now)).
			Unset("priorStatus")
		if cur.BountyStatus == api.BountyStatusHeld && cur.BountyDecisionKey == refundKey {
			filter = datastore.And(filter, datastore.Eq("bountyDecisionKey", refundKey))
			mut = mut.Unset("bountyDecisionKey").Unset("bountyDecisionPayouts")
		}
		res, err := col.UpdateOne(ctx, filter, mut, false)
		if err != nil || res.Matched > 0 {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
}

// ModerationSnapshotAnswer captures an immutable preview of an answer for moderation.targets@1.
func (s *QAStore) ModerationSnapshotAnswer(ctx context.Context, answerID string) (content.ModerationSnapshot, bool, error) {
	a, err := s.GetAnswer(ctx, answerID)
	if errors.Is(err, api.ErrAnswerNotFound) {
		return content.ModerationSnapshot{}, false, nil
	}
	if err != nil {
		return content.ModerationSnapshot{}, false, err
	}
	return content.ModerationSnapshot{
		TargetType:      api.TargetKindAnswer,
		TargetID:        a.AnswerID,
		AuthorAccountID: a.AuthorAccountID,
		AuthorUID:       a.AuthorUID,
		Body:            a.BodyMarkdown,
		MediaKeys:       a.ImageKeys,
		Status:          a.Status,
		CreatedAt:       a.CreatedAt,
	}, true, nil
}

// ModerationRemoveAnswer removes a reported answer and decrements question answerCount if active.
func (s *QAStore) ModerationRemoveAnswer(ctx context.Context, answerID, _ string, _ string, now int64) error {
	ds, err := s.requireStore()
	if err != nil {
		return err
	}
	ts := s.nowMillis(now)
	return ds.WithinTx(ctx, func(txCtx context.Context) error {
		aCol := ds.Collection(answersCollection)
		var doc answerDoc
		err := aCol.FindOne(txCtx, datastore.Eq("answerId", strings.TrimSpace(answerID)), datastore.FindOneOptions{}, &doc)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrAnswerNotFound
		}
		if err != nil {
			return err
		}
		if doc.Status == api.AnswerStatusDeleted {
			return nil
		}
		if _, err := aCol.UpdateOne(
			txCtx,
			datastore.Eq("answerId", doc.AnswerID),
			datastore.NewMutation().Set("status", api.AnswerStatusDeleted).Set("updatedAt", ts),
			false,
		); err != nil {
			return err
		}
		_, err = ds.Collection(questionsCollection).UpdateOne(
			txCtx,
			datastore.And(datastore.Eq("questionId", doc.QuestionID), datastore.Gt("answerCount", int64(0))),
			datastore.NewMutation().Inc("answerCount", int64(-1)).Set("updatedAt", ts),
			false,
		)
		return err
	})
}

// ModerationRestoreAnswer restores a previously moderation-removed answer if no duplicate active answer exists.
func (s *QAStore) ModerationRestoreAnswer(ctx context.Context, answerID, _ string, _ string, now int64) error {
	ds, err := s.requireStore()
	if err != nil {
		return err
	}
	ts := s.nowMillis(now)
	return ds.WithinTx(ctx, func(txCtx context.Context) error {
		aCol := ds.Collection(answersCollection)
		var doc answerDoc
		err := aCol.FindOne(txCtx, datastore.Eq("answerId", strings.TrimSpace(answerID)), datastore.FindOneOptions{}, &doc)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrAnswerNotFound
		}
		if err != nil {
			return err
		}
		if doc.Status == api.AnswerStatusActive {
			return nil
		}
		if _, err := aCol.UpdateOne(
			txCtx,
			datastore.Eq("answerId", doc.AnswerID),
			datastore.NewMutation().Set("status", api.AnswerStatusActive).Set("updatedAt", ts),
			false,
		); err != nil {
			if errors.Is(err, datastore.ErrDuplicateKey) {
				return api.ErrAnswerAlreadyExists
			}
			return err
		}
		_, err = ds.Collection(questionsCollection).UpdateOne(
			txCtx,
			datastore.Eq("questionId", doc.QuestionID),
			datastore.NewMutation().Inc("answerCount", int64(1)).Set("updatedAt", ts),
			false,
		)
		return err
	})
}

// ExportAccountData aggregates all Q&A records belonging to one account for dataexport.sources@1.
func (s *QAStore) ExportAccountData(ctx context.Context, accountID string) (api.ExportBundle, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.ExportBundle{}, err
	}
	bundle := api.ExportBundle{
		Questions:           []api.Question{},
		Answers:             []api.Answer{},
		Revisions:           []api.AnswerRevision{},
		Votes:               []api.AnswerVote{},
		SentInvitations:     []api.QuestionInvitation{},
		ReceivedInvitations: []api.QuestionInvitation{},
	}
	descCreated := datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("createdAt")}}

	var qDocs []questionDoc
	if err := ds.Collection(questionsCollection).Find(ctx, datastore.Eq("authorAccountId", accountID), descCreated, &qDocs); err != nil {
		return api.ExportBundle{}, err
	}
	for _, doc := range qDocs {
		bundle.Questions = append(bundle.Questions, toQuestion(doc))
	}

	var aDocs []answerDoc
	if err := ds.Collection(answersCollection).Find(ctx, datastore.Eq("authorAccountId", accountID), descCreated, &aDocs); err != nil {
		return api.ExportBundle{}, err
	}
	for _, doc := range aDocs {
		bundle.Answers = append(bundle.Answers, toAnswer(doc))
	}

	var rDocs []answerRevisionDoc
	if err := ds.Collection(answerRevisionsCollection).Find(ctx, datastore.Eq("editorAccountId", accountID), descCreated, &rDocs); err != nil {
		return api.ExportBundle{}, err
	}
	for _, doc := range rDocs {
		bundle.Revisions = append(bundle.Revisions, toAnswerRevision(doc))
	}

	var vDocs []answerVoteDoc
	if err := ds.Collection(answerVotesCollection).Find(ctx, datastore.Eq("accountId", accountID), descCreated, &vDocs); err != nil {
		return api.ExportBundle{}, err
	}
	for _, doc := range vDocs {
		bundle.Votes = append(bundle.Votes, toAnswerVote(doc))
	}

	var sDocs []invitationDoc
	if err := ds.Collection(invitationsCollection).Find(ctx, datastore.Eq("inviterAccountId", accountID), descCreated, &sDocs); err != nil {
		return api.ExportBundle{}, err
	}
	for _, doc := range sDocs {
		bundle.SentInvitations = append(bundle.SentInvitations, toInvitation(doc))
	}

	var recDocs []invitationDoc
	if err := ds.Collection(invitationsCollection).Find(ctx, datastore.Eq("inviteeAccountId", accountID), descCreated, &recDocs); err != nil {
		return api.ExportBundle{}, err
	}
	for _, doc := range recDocs {
		bundle.ReceivedInvitations = append(bundle.ReceivedInvitations, toInvitation(doc))
	}

	return bundle, nil
}

// CleanupAccountData anonymizes or deletes private Q&A data for cooling-off account deletion (accounts.cleanup@1).
func (s *QAStore) CleanupAccountData(ctx context.Context, accountID string) error {
	ds, err := s.requireStore()
	if err != nil {
		return err
	}
	const anonAccount = "deleted-account"
	now := s.nowMillis(0)

	// Delete private vote records and targeted invitations involving the account.
	if _, err := ds.Collection(answerVotesCollection).DeleteMany(ctx, datastore.Eq("accountId", accountID)); err != nil {
		return err
	}
	if _, err := ds.Collection(invitationsCollection).DeleteMany(ctx, datastore.Or(
		datastore.Eq("inviterAccountId", accountID),
		datastore.Eq("inviteeAccountId", accountID),
	)); err != nil {
		return err
	}
	// Anonymize authored questions, answers, and revisions while preserving community Q&A integrity.
	if _, err := ds.Collection(questionsCollection).UpdateMany(
		ctx,
		datastore.Eq("authorAccountId", accountID),
		datastore.NewMutation().Set("authorAccountId", anonAccount).Set("authorUid", int64(0)).Set("updatedAt", now),
	); err != nil {
		return err
	}
	// Soft-delete active answers owned by the deleted account to avoid partial-unique collision on "deleted-account",
	// while keeping anonymized text out of active uniqueness scope.
	if _, err := ds.Collection(answersCollection).UpdateMany(
		ctx,
		datastore.Eq("authorAccountId", accountID),
		datastore.NewMutation().Set("authorAccountId", anonAccount).Set("authorUid", int64(0)).Set("status", api.AnswerStatusDeleted).Set("updatedAt", now),
	); err != nil {
		return err
	}
	if _, err := ds.Collection(answerRevisionsCollection).UpdateMany(
		ctx,
		datastore.Eq("editorAccountId", accountID),
		datastore.NewMutation().Set("editorAccountId", anonAccount).Set("editorUid", int64(0)),
	); err != nil {
		return err
	}
	return nil
}
