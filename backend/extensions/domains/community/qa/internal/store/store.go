package store

import (
	"context"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/ports"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/ranking"
)

// AssetReferences structurally matches assets.references@1 without cross-leaf Go imports.
type AssetReferences = ports.AssetReferences

// QAStore implements api.Store over the datastore collections owned by domains.qa.
type QAStore struct {
	Store      datastore.Store
	Clock      clock.Source
	Random     io.Reader
	References AssetReferences
}

func (s *QAStore) requireStore() (datastore.Store, error) {
	if s == nil || s.Store == nil {
		return nil, api.ErrStorageUnavailable
	}
	return s.Store, nil
}

func (s *QAStore) nowMillis(explicit int64) int64 {
	if explicit > 0 {
		return explicit
	}
	return clock.Now(s.Clock).UnixMilli()
}

// NewID generates a time-ordered UUIDv7 identifier using the injected entropy source.
func (s *QAStore) NewID(nowMillis int64) (string, error) {
	now := s.nowMillis(nowMillis)
	return entropy.UUIDv7At(entropy.Reader(s.Random), time.UnixMilli(now))
}

func mapAssetRefError(err error) error {
	if err == nil {
		return nil
	}
	if strings.Contains(strings.ToLower(err.Error()), "ownership mismatch") {
		return api.ErrAssetOwnershipMismatch
	}
	return err
}

func (s *QAStore) syncEntityImages(ctx context.Context, owner, entityPrefix, entityID string, oldKeys, newKeys []string) error {
	if s.References == nil {
		return nil
	}
	entity := entityPrefix + "/" + entityID
	for i, key := range newKeys {
		if key == "" {
			continue
		}
		if err := s.References.Attach(ctx, owner, api.PurposeQAImage, entity, "image/"+strconv.Itoa(i), key); err != nil {
			return mapAssetRefError(err)
		}
	}
	for i := len(newKeys); i < len(oldKeys); i++ {
		if err := s.References.Detach(ctx, owner, api.PurposeQAImage, entity, "image/"+strconv.Itoa(i)); err != nil {
			return mapAssetRefError(err)
		}
	}
	return nil
}

func cleanStrings(in []string) []string {
	if len(in) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(in))
	for _, raw := range in {
		trimmed := strings.TrimSpace(raw)
		if trimmed != "" && !slices.Contains(out, trimmed) {
			out = append(out, trimmed)
		}
	}
	return out
}

func cleanInt64s(in []int64) []int64 {
	if len(in) == 0 {
		return []int64{}
	}
	out := make([]int64, 0, len(in))
	for _, id := range in {
		if id > 0 && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// CreateQuestion persists a new Q&A question document and binds its qa-image asset references.
func (s *QAStore) CreateQuestion(ctx context.Context, in api.CreateQuestionInput) (api.Question, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.Question{}, err
	}
	now := s.nowMillis(in.Now)
	qid := strings.TrimSpace(in.QuestionID)
	if qid == "" {
		qid, err = s.NewID(now)
		if err != nil {
			return api.Question{}, err
		}
	}
	topics := cleanStrings(in.Topics)
	tagIDs := cleanInt64s(in.TagIDs)
	imageKeys := cleanStrings(in.ImageKeys)

	bountyStatus := strings.TrimSpace(in.BountyStatus)
	if bountyStatus == "" {
		if in.BountyCoins > 0 {
			bountyStatus = api.BountyStatusHeld
		} else {
			bountyStatus = api.BountyStatusNone
		}
	}

	if err := s.syncEntityImages(ctx, in.AuthorAccountID, "question", qid, nil, imageKeys); err != nil {
		return api.Question{}, err
	}

	bountyPayer := ""
	if in.BountyCoins > 0 {
		bountyPayer = in.AuthorAccountID
	}

	doc := questionDoc{
		QuestionID:           qid,
		AuthorAccountID:      in.AuthorAccountID,
		AuthorUID:            in.AuthorUID,
		Title:                strings.TrimSpace(in.Title),
		BodyMarkdown:         in.BodyMarkdown,
		BodyHTML:             in.BodyHTML,
		Supplements:          []supplementDoc{},
		Topics:               topics,
		TagIDs:               tagIDs,
		ImageKeys:            imageKeys,
		Status:               api.QuestionStatusOpen,
		BountyCoins:          in.BountyCoins,
		BountyPayerAccountID: bountyPayer,
		BountyEscrowID:       strings.TrimSpace(in.BountyEscrowID),
		BountyStatus:    bountyStatus,
		BountyExpiresAt: in.BountyExpiresAt,
		BountyPayouts:   []bountyPayoutDoc{},
		AnswerCount:     0,
		ViewCount:       0,
		HotScore:        ranking.QuestionHotScore(0, 0, in.BountyCoins, now),
		CreatedAt:       now,
		UpdatedAt:       now,
	}

	if err := ds.Collection(questionsCollection).InsertOne(ctx, doc); err != nil {
		// Compensate attached asset references if document insertion fails.
		_ = s.syncEntityImages(ctx, in.AuthorAccountID, "question", qid, imageKeys, nil)
		if errors.Is(err, datastore.ErrDuplicateKey) {
			return api.Question{}, api.ErrConflict
		}
		return api.Question{}, err
	}
	return toQuestion(doc), nil
}

// GetQuestion fetches one question by UUIDv7 questionId.
func (s *QAStore) GetQuestion(ctx context.Context, questionID string) (api.Question, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.Question{}, err
	}
	var doc questionDoc
	err = ds.Collection(questionsCollection).FindOne(ctx, datastore.Eq("questionId", strings.TrimSpace(questionID)), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Question{}, api.ErrQuestionNotFound
	}
	if err != nil {
		return api.Question{}, err
	}
	return toQuestion(doc), nil
}

// BatchGetQuestions fetches multiple questions keyed by questionId.
func (s *QAStore) BatchGetQuestions(ctx context.Context, ids []string) (map[string]api.Question, error) {
	ds, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	clean := cleanStrings(ids)
	out := make(map[string]api.Question, len(clean))
	if len(clean) == 0 {
		return out, nil
	}
	var rows []questionDoc
	if err := ds.Collection(questionsCollection).Find(ctx, datastore.In("questionId", clean), datastore.FindOptions{}, &rows); err != nil {
		return nil, err
	}
	for _, doc := range rows {
		out[doc.QuestionID] = toQuestion(doc)
	}
	return out, nil
}

// ListQuestions returns filtered, sorted, bounded-paginated questions while excluding blocked authors and tags.
func (s *QAStore) ListQuestions(ctx context.Context, q api.ListQuestionsQuery) ([]api.Question, int64, error) {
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

	andFilters := make([]datastore.Filter, 0, 8)
	switch strings.TrimSpace(q.Status) {
	case api.QuestionStatusOpen, api.QuestionStatusResolved, api.QuestionStatusClosed:
		andFilters = append(andFilters, datastore.Eq("status", strings.TrimSpace(q.Status)))
	default:
		andFilters = append(andFilters, datastore.Ne("status", api.QuestionStatusDeleted))
	}
	if topic := strings.TrimSpace(q.Topic); topic != "" {
		andFilters = append(andFilters, datastore.Eq("topics", topic))
	}
	if tagIDs := cleanInt64s(q.TagIDs); len(tagIDs) > 0 {
		andFilters = append(andFilters, datastore.In("tagIds", tagIDs))
	}
	if blockedTags := cleanInt64s(q.BlockedTagIDs); len(blockedTags) > 0 {
		andFilters = append(andFilters, datastore.Nin("tagIds", blockedTags))
	}
	if q.BountyOnly {
		andFilters = append(andFilters, datastore.Gt("bountyCoins", int64(0)))
	}
	if q.AuthorUID != nil && *q.AuthorUID > 0 {
		andFilters = append(andFilters, datastore.Eq("authorUid", *q.AuthorUID))
	}
	if blockedAuthors := cleanStrings(q.BlockedAuthors); len(blockedAuthors) > 0 {
		andFilters = append(andFilters, datastore.Nin("authorAccountId", blockedAuthors))
	}

	filter := datastore.And(andFilters...)
	col := ds.Collection(questionsCollection)

	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Question{}, 0, nil
	}

	var sortFields []datastore.SortField
	switch q.Sort {
	case api.QuestionSortHot:
		sortFields = []datastore.SortField{datastore.Desc("hotScore"), datastore.Desc("createdAt"), datastore.Desc("questionId")}
	case api.QuestionSortBounty:
		sortFields = []datastore.SortField{datastore.Desc("bountyCoins"), datastore.Desc("createdAt"), datastore.Desc("questionId")}
	default:
		sortFields = []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("questionId")}
	}

	var rows []questionDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  sortFields,
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &rows); err != nil {
		return nil, 0, err
	}

	items := make([]api.Question, 0, len(rows))
	for _, doc := range rows {
		items = append(items, toQuestion(doc))
	}
	return items, total, nil
}

// UpdateQuestion applies partial edits to a non-deleted question and reconciles qa-image references.
func (s *QAStore) UpdateQuestion(ctx context.Context, in api.UpdateQuestionInput) (api.Question, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.Question{}, err
	}
	col := ds.Collection(questionsCollection)
	var curDoc questionDoc
	err = col.FindOne(ctx, datastore.Eq("questionId", strings.TrimSpace(in.QuestionID)), datastore.FindOneOptions{}, &curDoc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Question{}, api.ErrQuestionNotFound
	}
	if err != nil {
		return api.Question{}, err
	}
	if curDoc.Status == api.QuestionStatusDeleted {
		return api.Question{}, api.ErrQuestionClosed
	}

	now := s.nowMillis(in.Now)
	mut := datastore.NewMutation().Set("updatedAt", now)
	if in.Title != nil {
		mut = mut.Set("title", strings.TrimSpace(*in.Title))
	}
	if in.BodyMarkdown != nil {
		mut = mut.Set("bodyMarkdown", *in.BodyMarkdown)
	}
	if in.BodyHTML != nil {
		mut = mut.Set("bodyHtml", *in.BodyHTML)
	}
	if in.TopicsSet {
		mut = mut.Set("topics", cleanStrings(in.Topics))
	}
	if in.TagIDsSet {
		mut = mut.Set("tagIds", cleanInt64s(in.TagIDs))
	}
	if in.Status != nil {
		nextStatus := strings.TrimSpace(*in.Status)
		if nextStatus == api.QuestionStatusClosed && curDoc.BountyStatus == api.BountyStatusHeld {
			return api.Question{}, api.ErrQuestionHasHeldBounty
		}
		mut = mut.Set("status", nextStatus)
	}
	if in.ImageKeysSet {
		newKeys := cleanStrings(in.ImageKeys)
		if err := s.syncEntityImages(ctx, curDoc.AuthorAccountID, "question", curDoc.QuestionID, curDoc.ImageKeys, newKeys); err != nil {
			return api.Question{}, err
		}
		mut = mut.Set("imageKeys", newKeys)
	}

	var updated questionDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.And(datastore.Eq("questionId", curDoc.QuestionID), datastore.Ne("status", api.QuestionStatusDeleted)),
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Question{}, api.ErrQuestionNotFound
	}
	if err != nil {
		return api.Question{}, err
	}
	return toQuestion(updated), nil
}

// DeleteQuestion soft-deletes a question, strictly rejecting deletion while a bounty escrow is held.
func (s *QAStore) DeleteQuestion(ctx context.Context, questionID string, now int64) error {
	ds, err := s.requireStore()
	if err != nil {
		return err
	}
	col := ds.Collection(questionsCollection)
	var curDoc questionDoc
	err = col.FindOne(ctx, datastore.Eq("questionId", strings.TrimSpace(questionID)), datastore.FindOneOptions{}, &curDoc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.ErrQuestionNotFound
	}
	if err != nil {
		return err
	}
	if curDoc.Status == api.QuestionStatusDeleted {
		return api.ErrQuestionNotFound
	}
	if curDoc.BountyStatus == api.BountyStatusHeld {
		return api.ErrQuestionHasHeldBounty
	}

	ts := s.nowMillis(now)
	res, err := col.UpdateOne(
		ctx,
		datastore.And(
			datastore.Eq("questionId", curDoc.QuestionID),
			datastore.Ne("status", api.QuestionStatusDeleted),
			datastore.Ne("bountyStatus", api.BountyStatusHeld),
		),
		datastore.NewMutation().Set("status", api.QuestionStatusDeleted).Set("updatedAt", ts),
		false,
	)
	if err != nil {
		return err
	}
	if res.Matched == 0 {
		// Re-check whether a concurrent hold or delete occurred.
		var recheck questionDoc
		if reErr := col.FindOne(ctx, datastore.Eq("questionId", curDoc.QuestionID), datastore.FindOneOptions{}, &recheck); reErr == nil && recheck.BountyStatus == api.BountyStatusHeld {
			return api.ErrQuestionHasHeldBounty
		}
		return api.ErrQuestionNotFound
	}
	_ = s.syncEntityImages(ctx, curDoc.AuthorAccountID, "question", curDoc.QuestionID, curDoc.ImageKeys, nil)
	return nil
}

// IncrementQuestionViews atomically increments viewCount and refreshes hotScore.
func (s *QAStore) IncrementQuestionViews(ctx context.Context, questionID string) error {
	ds, err := s.requireStore()
	if err != nil {
		return err
	}
	col := ds.Collection(questionsCollection)
	var updated questionDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.And(datastore.Eq("questionId", strings.TrimSpace(questionID)), datastore.Ne("status", api.QuestionStatusDeleted)),
		datastore.NewMutation().Inc("viewCount", int64(1)),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	nextHot := ranking.QuestionHotScore(updated.AnswerCount, updated.ViewCount, updated.BountyCoins, updated.CreatedAt)
	_, err = col.UpdateOne(
		ctx,
		datastore.Eq("questionId", updated.QuestionID),
		datastore.NewMutation().Set("hotScore", nextHot),
		false,
	)
	return err
}

// AppendSupplement appends an immutable author clarification onto a non-deleted question.
func (s *QAStore) AppendSupplement(ctx context.Context, in api.AppendSupplementInput) (api.Question, api.QuestionSupplement, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.Question{}, api.QuestionSupplement{}, err
	}
	now := s.nowMillis(in.Now)
	suppID, err := s.NewID(now)
	if err != nil {
		return api.Question{}, api.QuestionSupplement{}, err
	}
	suppDoc := supplementDoc{
		SupplementID: suppID,
		BodyMarkdown: in.BodyMarkdown,
		BodyHTML:     in.BodyHTML,
		CreatedAt:    now,
	}

	var updated questionDoc
	err = ds.Collection(questionsCollection).FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("questionId", strings.TrimSpace(in.QuestionID)),
			datastore.Nin("status", []string{api.QuestionStatusDeleted, api.QuestionStatusClosed}),
		),
		datastore.NewMutation().Push("supplements", suppDoc).Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		// Distinguish missing vs closed/deleted.
		q, getErr := s.GetQuestion(ctx, in.QuestionID)
		if getErr != nil {
			return api.Question{}, api.QuestionSupplement{}, getErr
		}
		if q.Status == api.QuestionStatusClosed || q.Status == api.QuestionStatusDeleted {
			return api.Question{}, api.QuestionSupplement{}, api.ErrQuestionClosed
		}
		return api.Question{}, api.QuestionSupplement{}, api.ErrQuestionNotFound
	}
	if err != nil {
		return api.Question{}, api.QuestionSupplement{}, err
	}
	return toQuestion(updated), api.QuestionSupplement{
		SupplementID: suppDoc.SupplementID,
		BodyMarkdown: suppDoc.BodyMarkdown,
		BodyHTML:     suppDoc.BodyHTML,
		CreatedAt:    suppDoc.CreatedAt,
	}, nil
}

// CreateInvitation records a targeted answer invitation, enforcing unique (questionId, inviteeAccountId)
// and per-question quota atomically.
func (s *QAStore) CreateInvitation(ctx context.Context, in api.CreateInvitationInput) (api.QuestionInvitation, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.QuestionInvitation{}, err
	}
	if in.InviterAccountID == "" || in.InviteeAccountID == "" {
		return api.QuestionInvitation{}, api.ErrInvalidInput
	}
	if in.InviterAccountID == in.InviteeAccountID {
		return api.QuestionInvitation{}, api.ErrCannotInviteSelf
	}

	var created api.QuestionInvitation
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

		invCol := ds.Collection(invitationsCollection)
		if in.MaxPerQuestion > 0 {
			cnt, err := invCol.Count(txCtx, datastore.Eq("questionId", qDoc.QuestionID))
			if err != nil {
				return err
			}
			if cnt >= int64(in.MaxPerQuestion) {
				return api.ErrInvitationLimitReached
			}
		}

		now := s.nowMillis(in.Now)
		invID, err := s.NewID(now)
		if err != nil {
			return err
		}
		doc := invitationDoc{
			InvitationID:     invID,
			QuestionID:       qDoc.QuestionID,
			InviterAccountID: in.InviterAccountID,
			InviterUID:       in.InviterUID,
			InviteeAccountID: in.InviteeAccountID,
			InviteeUID:       in.InviteeUID,
			Message:          strings.TrimSpace(in.Message),
			CreatedAt:        now,
		}
		if err := invCol.InsertOne(txCtx, doc); err != nil {
			if errors.Is(err, datastore.ErrDuplicateKey) {
				return api.ErrInvitationAlreadyExists
			}
			return err
		}
		created = toInvitation(doc)
		return nil
	})
	if err != nil {
		return api.QuestionInvitation{}, err
	}
	return created, nil
}

// ListInvitations returns paginated targeted invitations for one question.
func (s *QAStore) ListInvitations(ctx context.Context, questionID string, page, pageSize int) ([]api.QuestionInvitation, int64, error) {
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
	col := ds.Collection(invitationsCollection)
	filter := datastore.Eq("questionId", strings.TrimSpace(questionID))
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.QuestionInvitation{}, 0, nil
	}
	var rows []invitationDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("invitationId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &rows); err != nil {
		return nil, 0, err
	}
	items := make([]api.QuestionInvitation, 0, len(rows))
	for _, doc := range rows {
		items = append(items, toInvitation(doc))
	}
	return items, total, nil
}
