// Package contributions implements cross-leaf passive contribution adapters for
// domains.qa: comments.targets@1 ("question", "answer"), space.works@1 ("question"),
// content.embed-resolvers@1 ("question", "answer"), feed.sources@1 ("question"),
// search.sources@1 ("qa"), tags.content-sources@1 ("question"),
// moderation.targets@1 ("question", "answer"), dataexport.sources@1 ("qa"),
// and accounts.cleanup@1 ("qa").
package contributions

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/bounty"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/ports"
)

// BlockingRelations structurally matches blocking.relations@1.
type BlockingRelations = ports.BlockingRelations

func firstImage(keys []string) string {
	for _, k := range keys {
		if k != "" {
			return k
		}
	}
	return ""
}

func summarize(body string, maxRunes int) string {
	trimmed := strings.TrimSpace(body)
	runes := []rune(trimmed)
	if len(runes) <= maxRunes {
		return trimmed
	}
	return string(runes[:maxRunes])
}

func toWorkSummary(q api.Question) content.WorkSummary {
	return content.WorkSummary{
		Kind:            api.TargetKindQuestion,
		ID:              q.QuestionID,
		Title:           q.Title,
		Summary:         summarize(q.BodyMarkdown, 200),
		CoverURL:        firstImage(q.ImageKeys),
		AuthorAccountID: q.AuthorAccountID,
		AuthorUID:       q.AuthorUID,
		Visibility:      "public",
		AgeRating:       "all",
		YouthApproved:   true,
		Popularity:      q.AnswerCount + q.ViewCount,
		CreatedAt:       q.CreatedAt,
		UpdatedAt:       q.UpdatedAt,
	}
}

// NewQuestionCommentTargetResolver builds the comments.targets@1 resolver for TargetType "question".
func NewQuestionCommentTargetResolver(st api.Store, blocking BlockingRelations) content.TargetResolver {
	return content.TargetResolver{
		TargetType: api.TargetKindQuestion,
		Resolve: func(ctx context.Context, ref, viewerAccountID, _ string) (content.ResolvedTarget, bool, error) {
			if st == nil {
				return content.ResolvedTarget{}, false, nil
			}
			qid := strings.TrimSpace(ref)
			if qid == "" {
				return content.ResolvedTarget{}, false, nil
			}
			q, err := st.GetQuestion(ctx, qid)
			if errors.Is(err, api.ErrQuestionNotFound) {
				return content.ResolvedTarget{}, false, nil
			}
			if err != nil {
				return content.ResolvedTarget{}, false, err
			}
			accessible := q.Status != api.QuestionStatusDeleted
			denyingReason := ""
			if !accessible {
				denyingReason = "deleted"
			}
			if accessible && blocking != nil && viewerAccountID != "" && viewerAccountID != q.AuthorAccountID {
				blocked, byOther, _, bErr := blocking.BlockRelations(ctx, viewerAccountID, q.AuthorAccountID, q.AuthorUID)
				if bErr != nil {
					return content.ResolvedTarget{}, false, bErr
				}
				if blocked || byOther {
					accessible = false
					denyingReason = "blocked"
				}
			}
			policyMode := "open"
			if q.Status == api.QuestionStatusClosed || q.Status == api.QuestionStatusDeleted {
				policyMode = "closed"
			}
			return content.ResolvedTarget{
				TargetType:     api.TargetKindQuestion,
				TargetID:       q.QuestionID,
				OwnerAccountID: q.AuthorAccountID,
				OwnerUID:       q.AuthorUID,
				Accessible:     accessible,
				DenyingReason:  denyingReason,
				Policy:         content.CommentPolicy{Mode: policyMode},
			}, true, nil
		},
	}
}

// NewAnswerCommentTargetResolver builds the comments.targets@1 resolver for TargetType "answer".
func NewAnswerCommentTargetResolver(st api.Store, blocking BlockingRelations) content.TargetResolver {
	return content.TargetResolver{
		TargetType: api.TargetKindAnswer,
		Resolve: func(ctx context.Context, ref, viewerAccountID, _ string) (content.ResolvedTarget, bool, error) {
			if st == nil {
				return content.ResolvedTarget{}, false, nil
			}
			aid := strings.TrimSpace(ref)
			if aid == "" {
				return content.ResolvedTarget{}, false, nil
			}
			a, err := st.GetAnswer(ctx, aid)
			if errors.Is(err, api.ErrAnswerNotFound) {
				return content.ResolvedTarget{}, false, nil
			}
			if err != nil {
				return content.ResolvedTarget{}, false, err
			}
			q, err := st.GetQuestion(ctx, a.QuestionID)
			if errors.Is(err, api.ErrQuestionNotFound) {
				return content.ResolvedTarget{}, false, nil
			}
			if err != nil {
				return content.ResolvedTarget{}, false, err
			}
			accessible := a.Status == api.AnswerStatusActive && q.Status != api.QuestionStatusDeleted
			denyingReason := ""
			if !accessible {
				denyingReason = "deleted"
			}
			if accessible && blocking != nil && viewerAccountID != "" && viewerAccountID != a.AuthorAccountID {
				blocked, byOther, _, bErr := blocking.BlockRelations(ctx, viewerAccountID, a.AuthorAccountID, a.AuthorUID)
				if bErr != nil {
					return content.ResolvedTarget{}, false, bErr
				}
				if blocked || byOther {
					accessible = false
					denyingReason = "blocked"
				}
			}
			policyMode := "open"
			if q.Status == api.QuestionStatusClosed || q.Status == api.QuestionStatusDeleted || a.Status != api.AnswerStatusActive {
				policyMode = "closed"
			}
			return content.ResolvedTarget{
				TargetType:     api.TargetKindAnswer,
				TargetID:       a.AnswerID,
				OwnerAccountID: a.AuthorAccountID,
				OwnerUID:       a.AuthorUID,
				Accessible:     accessible,
				DenyingReason:  denyingReason,
				Policy:         content.CommentPolicy{Mode: policyMode},
			}, true, nil
		},
	}
}

// NewSpaceProvider builds the space.works@1 provider for Kind "question".
func NewSpaceProvider(st api.Store) content.SpaceProvider {
	toQuery := func(q content.SpaceQuery) api.SpaceQuestionsQuery {
		return api.SpaceQuestionsQuery{
			AuthorAccountID: q.AuthorAccountID,
			Query:           q.Query,
			Sort:            q.Sort,
			MinCreatedAt:    q.MinCreatedAt,
			Limit:           q.Limit,
			CursorTime:      q.CursorTime,
			CursorID:        q.CursorID,
		}
	}
	return content.SpaceProvider{
		Kind: api.TargetKindQuestion,
		ListWorks: func(ctx context.Context, q content.SpaceQuery) ([]content.WorkSummary, bool, error) {
			if st == nil {
				return []content.WorkSummary{}, false, nil
			}
			rows, hasMore, err := st.ListSpaceQuestions(ctx, toQuery(q))
			if err != nil {
				return nil, false, err
			}
			out := make([]content.WorkSummary, 0, len(rows))
			for _, row := range rows {
				out = append(out, toWorkSummary(row))
			}
			return out, hasMore, nil
		},
		CountWorks: func(ctx context.Context, q content.SpaceQuery) (int64, error) {
			if st == nil {
				return 0, nil
			}
			return st.CountSpaceQuestions(ctx, toQuery(q))
		},
		ResolveWorks: func(ctx context.Context, _ string, ids []string) (map[string]content.WorkSummary, error) {
			if st == nil {
				return map[string]content.WorkSummary{}, nil
			}
			questions, err := st.BatchGetQuestions(ctx, ids)
			if err != nil {
				return nil, err
			}
			out := make(map[string]content.WorkSummary, len(questions))
			for id, q := range questions {
				if q.Status != api.QuestionStatusDeleted {
					out[id] = toWorkSummary(q)
				}
			}
			return out, nil
		},
	}
}

// NewQuestionEmbedResolver builds the content.embed-resolvers@1 resolver for Kind "question".
func NewQuestionEmbedResolver(st api.Store) content.EmbedResolver {
	return content.EmbedResolver{
		Kind: api.TargetKindQuestion,
		BatchResolve: func(ctx context.Context, _ string, ids []string) (map[string]content.EmbedCard, error) {
			out := make(map[string]content.EmbedCard, len(ids))
			if st == nil {
				return out, nil
			}
			questions, err := st.BatchGetQuestions(ctx, ids)
			if err != nil {
				return nil, err
			}
			for _, id := range ids {
				q, ok := questions[id]
				if !ok {
					out[id] = content.EmbedCard{Kind: api.TargetKindQuestion, ID: id, Available: false, Reason: "not_found"}
					continue
				}
				if q.Status == api.QuestionStatusDeleted {
					out[id] = content.EmbedCard{Kind: api.TargetKindQuestion, ID: id, Available: false, Reason: "deleted"}
					continue
				}
				out[id] = content.EmbedCard{
					Kind:      api.TargetKindQuestion,
					ID:        q.QuestionID,
					Title:     q.Title,
					Summary:   summarize(q.BodyMarkdown, 200),
					CoverURL:  firstImage(q.ImageKeys),
					AuthorUID: q.AuthorUID,
					Available: true,
				}
			}
			return out, nil
		},
	}
}

// NewAnswerEmbedResolver builds the content.embed-resolvers@1 resolver for Kind "answer".
func NewAnswerEmbedResolver(st api.Store) content.EmbedResolver {
	return content.EmbedResolver{
		Kind: api.TargetKindAnswer,
		BatchResolve: func(ctx context.Context, _ string, ids []string) (map[string]content.EmbedCard, error) {
			out := make(map[string]content.EmbedCard, len(ids))
			if st == nil {
				return out, nil
			}
			answers, err := st.BatchGetAnswers(ctx, ids)
			if err != nil {
				return nil, err
			}
			qIDs := make([]string, 0, len(answers))
			for _, a := range answers {
				qIDs = append(qIDs, a.QuestionID)
			}
			questions, err := st.BatchGetQuestions(ctx, qIDs)
			if err != nil {
				return nil, err
			}
			for _, id := range ids {
				a, ok := answers[id]
				if !ok {
					out[id] = content.EmbedCard{Kind: api.TargetKindAnswer, ID: id, Available: false, Reason: "not_found"}
					continue
				}
				q, qOK := questions[a.QuestionID]
				if !qOK || a.Status != api.AnswerStatusActive || q.Status == api.QuestionStatusDeleted {
					out[id] = content.EmbedCard{Kind: api.TargetKindAnswer, ID: id, Available: false, Reason: "deleted"}
					continue
				}
				out[id] = content.EmbedCard{
					Kind:      api.TargetKindAnswer,
					ID:        a.AnswerID,
					Title:     q.Title,
					Summary:   summarize(a.BodyMarkdown, 200),
					CoverURL:  firstImage(a.ImageKeys),
					AuthorUID: a.AuthorUID,
					Available: true,
				}
			}
			return out, nil
		},
	}
}

// NewFeedSource builds the feed.sources@1 contributor for Kind "question".
func NewFeedSource(st api.Store) content.FeedSource {
	return content.FeedSource{
		Kind: api.TargetKindQuestion,
		ListFeed: func(ctx context.Context, q content.FeedQuery) ([]content.FeedItem, bool, error) {
			if st == nil || len(q.AuthorAccountIDs) == 0 {
				return []content.FeedItem{}, false, nil
			}
			items, hasMore, err := st.ListFeedQuestions(ctx, q)
			if err != nil {
				return nil, false, err
			}
			for i := range items {
				items[i].Kind = api.TargetKindQuestion
			}
			return items, hasMore, nil
		},
	}
}

// NewSearchSource builds the search.sources@1 contributor for Kind "qa".
func NewSearchSource(st api.Store) content.SearchSource {
	return content.SearchSource{
		Kind: "qa",
		SearchLocal: func(ctx context.Context, q content.SearchFallbackQuery) ([]content.SearchItem, error) {
			if st == nil {
				return []content.SearchItem{}, nil
			}
			items, err := st.SearchLocalQA(ctx, q)
			if err != nil {
				return nil, err
			}
			for i := range items {
				items[i].Kind = "qa"
			}
			return items, nil
		},
	}
}

// NewTagContentSource builds the tags.content-sources@1 contributor for Kind "question".
func NewTagContentSource(st api.Store) content.TagContentSource {
	return content.TagContentSource{
		Kind: api.TargetKindQuestion,
		ListByTagIDs: func(ctx context.Context, q content.TagContentQuery) ([]content.TagWorkItem, bool, error) {
			if st == nil || len(q.TagIDs) == 0 {
				return []content.TagWorkItem{}, false, nil
			}
			items, hasMore, err := st.ListQuestionsByTagIDs(ctx, q)
			if err != nil {
				return nil, false, err
			}
			for i := range items {
				items[i].Kind = api.TargetKindQuestion
			}
			return items, hasMore, nil
		},
		CountByTags: func(ctx context.Context, tagIDs []int64) (int64, error) {
			if st == nil || len(tagIDs) == 0 {
				return 0, nil
			}
			return st.CountQuestionsByTagIDs(ctx, tagIDs)
		},
	}
}

// NewQuestionModerationTarget builds the moderation.targets@1 handler for TargetType "question".
func NewQuestionModerationTarget(st api.Store, clk clock.Source, escrow ports.CoinEscrow) content.ModerationTarget {
	return content.ModerationTarget{
		TargetType: api.TargetKindQuestion,
		Snapshot: func(ctx context.Context, targetID string) (content.ModerationSnapshot, bool, error) {
			if st == nil {
				return content.ModerationSnapshot{}, false, nil
			}
			return st.ModerationSnapshotQuestion(ctx, targetID)
		},
		Remove: func(ctx context.Context, targetID, moderatorID, reason string) error {
			if st == nil {
				return api.ErrStorageUnavailable
			}
			if err := st.ModerationRemoveQuestion(ctx, targetID, moderatorID, reason, clock.Now(clk).UnixMilli()); err != nil {
				return err
			}
			_, err := (bounty.Engine{Store: st, Escrow: escrow, Clock: clk}).ExpireQuestionBounty(ctx, targetID)
			return err
		},
		Restore: func(ctx context.Context, targetID, moderatorID, reason string) error {
			if st == nil {
				return api.ErrStorageUnavailable
			}
			return st.ModerationRestoreQuestion(ctx, targetID, moderatorID, reason, clock.Now(clk).UnixMilli())
		},
	}
}

// NewAnswerModerationTarget builds the moderation.targets@1 handler for TargetType "answer".
func NewAnswerModerationTarget(st api.Store, clk clock.Source) content.ModerationTarget {
	return content.ModerationTarget{
		TargetType: api.TargetKindAnswer,
		Snapshot: func(ctx context.Context, targetID string) (content.ModerationSnapshot, bool, error) {
			if st == nil {
				return content.ModerationSnapshot{}, false, nil
			}
			return st.ModerationSnapshotAnswer(ctx, targetID)
		},
		Remove: func(ctx context.Context, targetID, moderatorID, reason string) error {
			if st == nil {
				return api.ErrStorageUnavailable
			}
			return st.ModerationRemoveAnswer(ctx, targetID, moderatorID, reason, clock.Now(clk).UnixMilli())
		},
		Restore: func(ctx context.Context, targetID, moderatorID, reason string) error {
			if st == nil {
				return api.ErrStorageUnavailable
			}
			return st.ModerationRestoreAnswer(ctx, targetID, moderatorID, reason, clock.Now(clk).UnixMilli())
		},
	}
}

// NewExportSource builds the dataexport.sources@1 contributor writing qa-export.json.
func NewExportSource(st api.Store) content.ExportSource {
	return content.ExportSource{
		ID:       "qa",
		Filename: "qa-export.json",
		Export: func(ctx context.Context, accountID string) ([]byte, error) {
			if st == nil {
				return nil, api.ErrStorageUnavailable
			}
			bundle, err := st.ExportAccountData(ctx, accountID)
			if err != nil {
				return nil, err
			}
			return marshalExportBundle(bundle)
		},
	}
}

// NewCleanupHook builds the accounts.cleanup@1 hook for domains.qa.
func NewCleanupHook(st api.Store) content.CleanupHook {
	return content.CleanupHook{
		ID: "qa",
		AnonymizeAccount: func(ctx context.Context, accountID string) error {
			if st == nil {
				return api.ErrStorageUnavailable
			}
			return st.CleanupAccountData(ctx, accountID)
		},
	}
}
