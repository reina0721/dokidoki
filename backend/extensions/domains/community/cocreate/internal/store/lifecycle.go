package store

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/api"
)

func (s *CocreateStore) SearchLocal(ctx context.Context, kind string, q content.SearchFallbackQuery) ([]content.SearchItem, error) {
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	limit := q.Limit
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	keyword := strings.TrimSpace(q.Keyword)

	switch kind {
	case "poll":
		var clauses []datastore.Filter
		if keyword != "" {
			clauses = append(clauses, datastore.Or(
				datastore.Contains("title", keyword, true),
				datastore.Contains("description", keyword, true),
			))
		}
		if q.AuthorUID != nil {
			clauses = append(clauses, datastore.Eq("creatorUid", *q.AuthorUID))
		}
		var docs []pollDoc
		if err := ds.Collection(colPolls).Find(
			ctx,
			datastore.And(clauses...),
			datastore.FindOptions{
				Sort:  []datastore.SortField{datastore.Desc("createdAt")},
				Limit: int64(limit),
			},
			&docs,
		); err != nil {
			return nil, err
		}
		items := make([]content.SearchItem, 0, len(docs))
		for _, d := range docs {
			var cover string
			for _, o := range d.Options {
				if o.ImageKey != "" {
					cover = o.ImageKey
					break
				}
			}
			items = append(items, content.SearchItem{
				Kind:            "poll",
				ID:              d.PollID,
				Title:           d.Title,
				Snippet:         truncateRunes(d.Description, 200),
				CoverURL:        cover,
				AuthorAccountID: d.CreatorAccountID,
				AuthorUID:       d.CreatorUID,
				PublishedAt:     d.CreatedAt,
				Score:           1.0,
			})
		}
		return items, nil

	case "debate":
		var clauses []datastore.Filter
		if keyword != "" {
			clauses = append(clauses, datastore.Or(
				datastore.Contains("title", keyword, true),
				datastore.Contains("description", keyword, true),
				datastore.Contains("redLabel", keyword, true),
				datastore.Contains("blueLabel", keyword, true),
			))
		}
		if q.AuthorUID != nil {
			clauses = append(clauses, datastore.Eq("creatorUid", *q.AuthorUID))
		}
		var docs []debateDoc
		if err := ds.Collection(colDebates).Find(
			ctx,
			datastore.And(clauses...),
			datastore.FindOptions{
				Sort:  []datastore.SortField{datastore.Desc("createdAt")},
				Limit: int64(limit),
			},
			&docs,
		); err != nil {
			return nil, err
		}
		items := make([]content.SearchItem, 0, len(docs))
		for _, d := range docs {
			items = append(items, content.SearchItem{
				Kind:            "debate",
				ID:              d.DebateID,
				Title:           d.Title,
				Snippet:         truncateRunes(d.Description, 200),
				AuthorAccountID: d.CreatorAccountID,
				AuthorUID:       d.CreatorUID,
				PublishedAt:     d.CreatedAt,
				Score:           1.0,
			})
		}
		return items, nil

	case "form":
		var clauses []datastore.Filter
		if keyword != "" {
			clauses = append(clauses, datastore.Or(
				datastore.Contains("title", keyword, true),
				datastore.Contains("description", keyword, true),
			))
		}
		if q.AuthorUID != nil {
			clauses = append(clauses, datastore.Eq("ownerUid", *q.AuthorUID))
		}
		var docs []formDoc
		if err := ds.Collection(colForms).Find(
			ctx,
			datastore.And(clauses...),
			datastore.FindOptions{
				Sort:  []datastore.SortField{datastore.Desc("createdAt")},
				Limit: int64(limit),
			},
			&docs,
		); err != nil {
			return nil, err
		}
		items := make([]content.SearchItem, 0, len(docs))
		for _, d := range docs {
			items = append(items, content.SearchItem{
				Kind:            "form",
				ID:              d.FormID,
				Title:           d.Title,
				Snippet:         truncateRunes(d.Description, 200),
				AuthorAccountID: d.OwnerAccountID,
				AuthorUID:       d.OwnerUID,
				PublishedAt:     d.CreatedAt,
				Score:           1.0,
			})
		}
		return items, nil
	default:
		return []content.SearchItem{}, nil
	}
}

func (s *CocreateStore) ExportAccountData(ctx context.Context, accountID string) (api.ExportBundle, error) {
	ds, err := s.store()
	if err != nil {
		return api.ExportBundle{}, err
	}
	var bundle api.ExportBundle

	var polls []pollDoc
	if err := ds.Collection(colPolls).Find(ctx, datastore.Eq("creatorAccountId", accountID), datastore.FindOptions{}, &polls); err != nil {
		return api.ExportBundle{}, err
	}
	for _, d := range polls {
		bundle.Polls = append(bundle.Polls, fromPollDoc(d))
	}

	var votes []pollVoteDoc
	if err := ds.Collection(colPollVotes).Find(ctx, datastore.Eq("accountId", accountID), datastore.FindOptions{}, &votes); err != nil {
		return api.ExportBundle{}, err
	}
	for _, d := range votes {
		bundle.PollVotes = append(bundle.PollVotes, fromPollVoteDoc(d))
	}

	var debates []debateDoc
	if err := ds.Collection(colDebates).Find(ctx, datastore.Eq("creatorAccountId", accountID), datastore.FindOptions{}, &debates); err != nil {
		return api.ExportBundle{}, err
	}
	for _, d := range debates {
		bundle.Debates = append(bundle.Debates, fromDebateDoc(d))
	}

	var stances []debateStanceDoc
	if err := ds.Collection(colDebateStances).Find(ctx, datastore.Eq("accountId", accountID), datastore.FindOptions{}, &stances); err != nil {
		return api.ExportBundle{}, err
	}
	for _, d := range stances {
		bundle.DebateStances = append(bundle.DebateStances, fromDebateStanceDoc(d))
	}

	var comments []debateCommentDoc
	if err := ds.Collection(colDebateComments).Find(ctx, datastore.Eq("accountId", accountID), datastore.FindOptions{}, &comments); err != nil {
		return api.ExportBundle{}, err
	}
	for _, d := range comments {
		bundle.DebateComments = append(bundle.DebateComments, fromDebateCommentDoc(d))
	}

	var danmaku []debateDanmakuDoc
	if err := ds.Collection(colDebateDanmaku).Find(ctx, datastore.Eq("accountId", accountID), datastore.FindOptions{}, &danmaku); err != nil {
		return api.ExportBundle{}, err
	}
	for _, d := range danmaku {
		bundle.DebateDanmaku = append(bundle.DebateDanmaku, fromDebateDanmakuDoc(d))
	}

	var forms []formDoc
	if err := ds.Collection(colForms).Find(ctx, datastore.Eq("ownerAccountId", accountID), datastore.FindOptions{}, &forms); err != nil {
		return api.ExportBundle{}, err
	}
	for _, d := range forms {
		bundle.Forms = append(bundle.Forms, fromFormDoc(d))
	}

	var subs []formSubmissionDoc
	if err := ds.Collection(colFormSubmissions).Find(ctx, datastore.Eq("accountId", accountID), datastore.FindOptions{}, &subs); err != nil {
		return api.ExportBundle{}, err
	}
	for _, d := range subs {
		bundle.FormSubmissions = append(bundle.FormSubmissions, fromFormSubmissionDoc(d))
	}

	var remixes []remixNodeDoc
	if err := ds.Collection(colRemixNodes).Find(ctx, datastore.Eq("authorAccountId", accountID), datastore.FindOptions{}, &remixes); err != nil {
		return api.ExportBundle{}, err
	}
	for _, d := range remixes {
		bundle.RemixNodes = append(bundle.RemixNodes, fromRemixNodeDoc(d))
	}

	return bundle, nil
}

func (s *CocreateStore) CleanupAccountData(ctx context.Context, accountID string) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	anonID := "deleted:" + accountID
	if _, err := ds.Collection(colPolls).UpdateMany(ctx, datastore.Eq("creatorAccountId", accountID), datastore.NewMutation().Set("creatorAccountId", anonID).Set("creatorUid", int64(0))); err != nil {
		return err
	}
	if _, err := ds.Collection(colPollVotes).UpdateMany(ctx, datastore.Eq("accountId", accountID), datastore.NewMutation().Set("accountId", anonID).Set("uid", int64(0))); err != nil {
		return err
	}
	if _, err := ds.Collection(colDebates).UpdateMany(ctx, datastore.Eq("creatorAccountId", accountID), datastore.NewMutation().Set("creatorAccountId", anonID).Set("creatorUid", int64(0))); err != nil {
		return err
	}
	if _, err := ds.Collection(colDebateStances).UpdateMany(ctx, datastore.Eq("accountId", accountID), datastore.NewMutation().Set("accountId", anonID).Set("uid", int64(0))); err != nil {
		return err
	}
	if _, err := ds.Collection(colDebateComments).UpdateMany(ctx, datastore.Eq("accountId", accountID), datastore.NewMutation().Set("accountId", anonID).Set("uid", int64(0))); err != nil {
		return err
	}
	if _, err := ds.Collection(colDebateDanmaku).UpdateMany(ctx, datastore.Eq("accountId", accountID), datastore.NewMutation().Set("accountId", anonID).Set("uid", int64(0))); err != nil {
		return err
	}
	if _, err := ds.Collection(colForms).UpdateMany(ctx, datastore.Eq("ownerAccountId", accountID), datastore.NewMutation().Set("ownerAccountId", anonID).Set("ownerUid", int64(0))); err != nil {
		return err
	}
	if _, err := ds.Collection(colFormSubmissions).UpdateMany(ctx, datastore.Eq("accountId", accountID), datastore.NewMutation().Set("accountId", anonID).Set("uid", int64(0)).Set("answers", map[string]any{})); err != nil {
		return err
	}
	if _, err := ds.Collection(colFormExports).DeleteMany(ctx, datastore.Eq("ownerAccountId", accountID)); err != nil {
		return err
	}
	if _, err := ds.Collection(colRemixNodes).UpdateMany(ctx, datastore.Eq("authorAccountId", accountID), datastore.NewMutation().Set("authorAccountId", anonID).Set("authorUid", int64(0))); err != nil {
		return err
	}
	return nil
}

func truncateRunes(s string, maxRunes int) string {
	trimmed := strings.TrimSpace(s)
	runes := []rune(trimmed)
	if len(runes) <= maxRunes {
		return trimmed
	}
	return string(runes[:maxRunes])
}
