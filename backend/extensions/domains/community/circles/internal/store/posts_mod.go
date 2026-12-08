package store

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/internal/template"
)

// CreateFlair adds a new sub-flair with optional structured post template fields.
func (s *CircleStore) CreateFlair(ctx context.Context, in api.CreateFlairInput) (api.Flair, error) {
	ds, err := s.ds()
	if err != nil {
		return api.Flair{}, err
	}
	ts := s.nowMillis(in.Now)
	flairID, err := s.newUUID(ts)
	if err != nil {
		return api.Flair{}, err
	}
	doc := flairDoc{
		FlairID:        flairID,
		CircleID:       in.CircleID,
		Name:           in.Name,
		Description:    in.Description,
		Color:          in.Color,
		SortOrder:      in.SortOrder,
		TemplateFields: toTemplateFieldDocs(in.TemplateFields),
		CreatedAt:      ts,
		UpdatedAt:      ts,
	}
	err = s.withTx(ctx, func(txCtx context.Context) error {
		if in.MaxFlairsPerCircle > 0 {
			cnt, countErr := ds.Collection(circleFlairsCollection).Count(txCtx, datastore.Eq("circleId", in.CircleID))
			if countErr != nil {
				return countErr
			}
			if cnt >= int64(in.MaxFlairsPerCircle) {
				return api.ErrFlairLimitReached
			}
		}
		return ds.Collection(circleFlairsCollection).InsertOne(txCtx, doc)
	})
	return fromFlairDoc(doc), err
}

// GetFlair fetches a flair owned by circleID.
func (s *CircleStore) GetFlair(ctx context.Context, circleID, flairID string) (api.Flair, error) {
	ds, err := s.ds()
	if err != nil {
		return api.Flair{}, err
	}
	var doc flairDoc
	err = ds.Collection(circleFlairsCollection).FindOne(ctx, datastore.And(
		datastore.Eq("circleId", circleID),
		datastore.Eq("flairId", flairID),
	), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Flair{}, api.ErrFlairNotFound
	}
	if err != nil {
		return api.Flair{}, err
	}
	return fromFlairDoc(doc), nil
}

// ListFlairs lists all flairs for circleID ordered by sortOrder ASC, createdAt ASC.
func (s *CircleStore) ListFlairs(ctx context.Context, circleID string) ([]api.Flair, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	var docs []flairDoc
	if err := ds.Collection(circleFlairsCollection).Find(ctx, datastore.Eq("circleId", circleID), datastore.FindOptions{
		Sort: []datastore.SortField{datastore.Asc("sortOrder"), datastore.Asc("createdAt")},
	}, &docs); err != nil {
		return nil, err
	}
	rows := make([]api.Flair, 0, len(docs))
	for _, doc := range docs {
		rows = append(rows, fromFlairDoc(doc))
	}
	return rows, nil
}

// UpdateFlair mutates a flair's metadata or templateFields.
func (s *CircleStore) UpdateFlair(ctx context.Context, in api.UpdateFlairInput) (api.Flair, error) {
	ds, err := s.ds()
	if err != nil {
		return api.Flair{}, err
	}
	ts := s.nowMillis(in.Now)
	filter := datastore.And(
		datastore.Eq("circleId", in.CircleID),
		datastore.Eq("flairId", in.FlairID),
	)
	var cur flairDoc
	err = ds.Collection(circleFlairsCollection).FindOne(ctx, filter, datastore.FindOneOptions{}, &cur)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Flair{}, api.ErrFlairNotFound
	}
	if err != nil {
		return api.Flair{}, err
	}
	mut := datastore.NewMutation().Set("updatedAt", ts)
	if in.Name != nil {
		mut = mut.Set("name", *in.Name)
		cur.Name = *in.Name
	}
	if in.Description != nil {
		mut = mut.Set("description", *in.Description)
		cur.Description = *in.Description
	}
	if in.Color != nil {
		mut = mut.Set("color", *in.Color)
		cur.Color = *in.Color
	}
	if in.SortOrder != nil {
		mut = mut.Set("sortOrder", *in.SortOrder)
		cur.SortOrder = *in.SortOrder
	}
	if in.TemplateFieldsSet {
		docs := toTemplateFieldDocs(in.TemplateFields)
		mut = mut.Set("templateFields", docs)
		cur.TemplateFields = docs
	}
	cur.UpdatedAt = ts
	if _, err := ds.Collection(circleFlairsCollection).UpdateOne(ctx, filter, mut, false); err != nil {
		return api.Flair{}, err
	}
	return fromFlairDoc(cur), nil
}

// DeleteFlair removes a flair from circleID.
func (s *CircleStore) DeleteFlair(ctx context.Context, circleID, flairID string) error {
	ds, err := s.ds()
	if err != nil {
		return err
	}
	deleted, err := ds.Collection(circleFlairsCollection).DeleteOne(ctx, datastore.And(
		datastore.Eq("circleId", circleID),
		datastore.Eq("flairId", flairID),
	))
	if err != nil {
		return err
	}
	if deleted == 0 {
		return api.ErrFlairNotFound
	}
	return nil
}

// CreatePost persists a new forum post, attaches media references, and increments circle postCount.
func (s *CircleStore) CreatePost(ctx context.Context, in api.CreatePostInput) (api.CirclePost, error) {
	ds, err := s.ds()
	if err != nil {
		return api.CirclePost{}, err
	}
	ts := s.nowMillis(in.Now)
	postID, err := s.newUUID(ts)
	if err != nil {
		return api.CirclePost{}, err
	}
	status := in.Status
	if status == "" {
		status = api.PostStatusActive
	}
	post := api.CirclePost{
		PostID:          postID,
		CircleID:        in.CircleID,
		FlairID:         in.FlairID,
		AuthorAccountID: in.AuthorAccountID,
		AuthorUID:       in.AuthorUID,
		Title:           in.Title,
		Body:            in.Body,
		TemplateValues:  maps.Clone(in.TemplateValues),
		MediaKeys:       slices.Clone(in.MediaKeys),
		TagIDs:          slices.Clone(in.TagIDs),
		Status:          status,
		Flagged:         in.Flagged,
		HotScore:        in.HotScore,
		IPRegion:        in.IPRegion,
		LastRepliedAt:   ts,
		CreatedAt:       ts,
		UpdatedAt:       ts,
	}
	if post.TemplateValues == nil {
		post.TemplateValues = map[string]string{}
	}
	if post.MediaKeys == nil {
		post.MediaKeys = []string{}
	}
	if post.TagIDs == nil {
		post.TagIDs = []int64{}
	}
	err = s.withTx(ctx, func(txCtx context.Context) error {
		if insErr := ds.Collection(circlePostsCollection).InsertOne(txCtx, toPostDoc(post)); insErr != nil {
			return insErr
		}
		if status == api.PostStatusActive {
			if _, updErr := ds.Collection(circlesCollection).UpdateOne(txCtx,
				datastore.Eq("circleId", in.CircleID),
				datastore.NewMutation().Inc("postCount", int64(1)).Set("updatedAt", ts),
				false,
			); updErr != nil {
				return updErr
			}
		}
		return nil
	})
	if err != nil {
		return api.CirclePost{}, err
	}
	if err := s.syncPostAssets(ctx, in.AuthorAccountID, postID, nil, post.MediaKeys); err != nil {
		cleanupCtx := s.detachTx(context.WithoutCancel(ctx))
		_ = s.withTx(cleanupCtx, func(txCtx context.Context) error {
			_, _ = ds.Collection(circlePostsCollection).DeleteOne(txCtx, datastore.Eq("postId", postID))
			if status == api.PostStatusActive {
				_, _ = ds.Collection(circlesCollection).UpdateOne(txCtx,
					datastore.And(datastore.Eq("circleId", in.CircleID), datastore.Gt("postCount", int64(0))),
					datastore.NewMutation().Inc("postCount", int64(-1)).Set("updatedAt", ts),
					false,
				)
			}
			return nil
		})
		return api.CirclePost{}, err
	}
	return post, nil
}

// GetPost fetches a post by postId.
func (s *CircleStore) GetPost(ctx context.Context, postID string) (api.CirclePost, error) {
	ds, err := s.ds()
	if err != nil {
		return api.CirclePost{}, err
	}
	var doc circlePostDoc
	err = ds.Collection(circlePostsCollection).FindOne(ctx, datastore.Eq("postId", postID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.CirclePost{}, api.ErrPostNotFound
	}
	if err != nil {
		return api.CirclePost{}, err
	}
	return fromPostDoc(doc), nil
}

// BatchGetPosts retrieves multiple circle posts by postId.
func (s *CircleStore) BatchGetPosts(ctx context.Context, postIDs []string) (map[string]api.CirclePost, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	if len(postIDs) == 0 {
		return map[string]api.CirclePost{}, nil
	}
	var docs []circlePostDoc
	if err := ds.Collection(circlePostsCollection).Find(ctx, datastore.In("postId", postIDs), datastore.FindOptions{}, &docs); err != nil {
		return nil, err
	}
	out := make(map[string]api.CirclePost, len(docs))
	for _, doc := range docs {
		p := fromPostDoc(doc)
		out[p.PostID] = p
	}
	return out, nil
}

// ListPosts queries circle posts using the dual-mode forum compound indexes
// (last_replied / latest / hot) with optional flairId and essenceOnly filters.
func (s *CircleStore) ListPosts(ctx context.Context, q api.ListPostsQuery) ([]api.CirclePost, int64, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePage(q.Page, q.PageSize)
	clauses := []datastore.Filter{
		datastore.Eq("circleId", q.CircleID),
		datastore.Eq("status", api.PostStatusActive),
	}
	if q.FlairID != "" {
		clauses = append(clauses, datastore.Eq("flairId", q.FlairID))
	}
	if q.EssenceOnly {
		clauses = append(clauses, datastore.Eq("essence", true))
	}
	if q.EssenceCategory != "" {
		clauses = append(clauses, datastore.Eq("essenceCategory", q.EssenceCategory))
	}
	if q.Query != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Contains("title", q.Query, true),
			datastore.Contains("body", q.Query, true),
		))
	}
	if len(q.ExcludedAuthors) > 0 {
		clauses = append(clauses, datastore.Nin("authorAccountId", q.ExcludedAuthors))
	}
	if len(q.ExcludedTagIDs) > 0 {
		clauses = append(clauses, datastore.Nin("tagIds", q.ExcludedTagIDs))
	}
	filter := datastore.And(clauses...)

	var sortSpec []datastore.SortField
	switch q.Sort {
	case api.PostSortLatest:
		sortSpec = []datastore.SortField{datastore.Desc("pinned"), datastore.Desc("createdAt"), datastore.Desc("postId")}
	case api.PostSortHot:
		sortSpec = []datastore.SortField{datastore.Desc("pinned"), datastore.Desc("hotScore"), datastore.Desc("postId")}
	default:
		if q.EssenceOnly && q.Sort == "" {
			sortSpec = []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("postId")}
		} else {
			sortSpec = []datastore.SortField{datastore.Desc("pinned"), datastore.Desc("lastRepliedAt"), datastore.Desc("postId")}
		}
	}

	col := ds.Collection(circlePostsCollection)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []circlePostDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  sortSpec,
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	rows := make([]api.CirclePost, 0, len(docs))
	for _, doc := range docs {
		rows = append(rows, fromPostDoc(doc))
	}
	return rows, total, nil
}

// ListEssence aggregates curated essence posts plus distinct essence categories for circleID.
func (s *CircleStore) ListEssence(ctx context.Context, q api.ListPostsQuery) (api.EssenceListing, error) {
	q.EssenceOnly = true
	if q.Sort == "" {
		q.Sort = api.PostSortLatest
	}
	posts, total, err := s.ListPosts(ctx, q)
	if err != nil {
		return api.EssenceListing{}, err
	}
	ds, err := s.ds()
	if err != nil {
		return api.EssenceListing{}, err
	}
	var rows []struct {
		EssenceCategory string `store:"essenceCategory"`
	}
	if err := ds.Collection(circlePostsCollection).Find(ctx, datastore.And(
		datastore.Eq("circleId", q.CircleID),
		datastore.Eq("status", api.PostStatusActive),
		datastore.Eq("essence", true),
		datastore.Gt("essenceCategory", ""),
	), datastore.FindOptions{
		Projection: []string{"essenceCategory"},
	}, &rows); err != nil {
		return api.EssenceListing{}, err
	}
	catSet := make(map[string]struct{})
	for _, row := range rows {
		if row.EssenceCategory != "" {
			catSet[row.EssenceCategory] = struct{}{}
		}
	}
	cats := make([]string, 0, len(catSet))
	for c := range catSet {
		cats = append(cats, c)
	}
	slices.Sort(cats)
	return api.EssenceListing{Posts: posts, Total: total, Categories: cats}, nil
}

// UpdatePost updates an owned circle post and syncs media asset references.
func (s *CircleStore) UpdatePost(ctx context.Context, in api.UpdatePostInput) (api.CirclePost, error) {
	ds, err := s.ds()
	if err != nil {
		return api.CirclePost{}, err
	}
	ts := s.nowMillis(in.Now)

	var cur circlePostDoc
	if err := ds.Collection(circlePostsCollection).FindOne(ctx, datastore.Eq("postId", in.PostID), datastore.FindOneOptions{}, &cur); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.CirclePost{}, api.ErrPostNotFound
		}
		return api.CirclePost{}, err
	}
	if cur.AuthorAccountID != in.ActorAccountID {
		return api.CirclePost{}, api.ErrForbidden
	}

	mut := datastore.NewMutation().Set("updatedAt", ts)
	if in.FlairID != nil {
		mut = mut.Set("flairId", *in.FlairID)
		cur.FlairID = *in.FlairID
	}
	if in.Title != nil {
		mut = mut.Set("title", *in.Title)
		cur.Title = *in.Title
	}
	if in.Body != nil {
		mut = mut.Set("body", *in.Body)
		cur.Body = *in.Body
	}
	if in.TemplateValuesSet {
		cloned := maps.Clone(in.TemplateValues)
		mut = mut.Set("templateValues", cloned)
		cur.TemplateValues = cloned
	}
	if in.Flagged != nil {
		mut = mut.Set("flagged", *in.Flagged)
		cur.Flagged = *in.Flagged
	}
	if in.MediaKeysSet {
		if err := s.syncPostAssets(ctx, in.ActorAccountID, cur.PostID, cur.MediaKeys, in.MediaKeys); err != nil {
			return api.CirclePost{}, err
		}
		cur.MediaKeys = slices.Clone(in.MediaKeys)
		mut = mut.Set("mediaKeys", cur.MediaKeys)
	}
	if in.TagIDsSet {
		cur.TagIDs = slices.Clone(in.TagIDs)
		mut = mut.Set("tagIds", cur.TagIDs)
	}
	cur.UpdatedAt = ts
	if _, err := ds.Collection(circlePostsCollection).UpdateOne(ctx, datastore.Eq("postId", in.PostID), mut, false); err != nil {
		return api.CirclePost{}, err
	}
	return fromPostDoc(cur), nil
}

// DeletePostByAuthor archives an author's own post into removed-circle-posts.
func (s *CircleStore) DeletePostByAuthor(ctx context.Context, postID, actorAccountID string, now int64) error {
	ds, err := s.ds()
	if err != nil {
		return err
	}
	ts := s.nowMillis(now)
	var archived circlePostDoc
	err = s.withTx(ctx, func(txCtx context.Context) error {
		var cur circlePostDoc
		if err := ds.Collection(circlePostsCollection).FindOne(txCtx, datastore.Eq("postId", postID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrPostNotFound
			}
			return err
		}
		if cur.AuthorAccountID != actorAccountID {
			return api.ErrForbidden
		}
		archived = cur
		return s.archivePostTx(txCtx, ds, cur, actorAccountID, "author_deleted", ts)
	})
	if err != nil {
		return err
	}
	if s.References != nil && len(archived.MediaKeys) > 0 {
		return s.References.Mark(s.detachTx(ctx), "circle-post/"+archived.PostID, "archived")
	}
	return nil
}

func (s *CircleStore) archivePostTx(txCtx context.Context, ds datastore.Store, cur circlePostDoc, actorAccountID, reason string, ts int64) error {
	if _, err := ds.Collection(removedPostsCollection).ReplaceOne(txCtx,
		datastore.Eq("postId", cur.PostID),
		removedPostDoc{
			PostID:       cur.PostID,
			CircleID:     cur.CircleID,
			Snapshot:     cur,
			RemovedBy:    actorAccountID,
			RemoveReason: reason,
			RemovedAt:    ts,
			MediaKeys:    slices.Clone(cur.MediaKeys),
		},
		true,
	); err != nil {
		return err
	}
	if _, err := ds.Collection(circlePostsCollection).DeleteOne(txCtx, datastore.Eq("postId", cur.PostID)); err != nil {
		return err
	}
	if cur.Status == api.PostStatusActive {
		if _, err := ds.Collection(circlesCollection).UpdateOne(txCtx,
			datastore.And(
				datastore.Eq("circleId", cur.CircleID),
				datastore.Gt("postCount", int64(0)),
			),
			datastore.NewMutation().Inc("postCount", int64(-1)).Set("updatedAt", ts),
			false,
		); err != nil {
			return err
		}
	}
	return nil
}

// BumpLastReplied advances lastRepliedAt, optionally increments replyCount, and recomputes hotScore.
func (s *CircleStore) BumpLastReplied(ctx context.Context, postID string, replyDelta int64, repliedAt int64, hotGravity float64) (api.CirclePost, error) {
	ds, err := s.ds()
	if err != nil {
		return api.CirclePost{}, err
	}
	ts := s.nowMillis(repliedAt)
	var updated api.CirclePost
	err = s.withTx(ctx, func(txCtx context.Context) error {
		var cur circlePostDoc
		if err := ds.Collection(circlePostsCollection).FindOne(txCtx, datastore.And(
			datastore.Eq("postId", postID),
			datastore.Eq("status", api.PostStatusActive),
		), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrPostNotFound
			}
			return err
		}
		if cur.Locked {
			return api.ErrPostLocked
		}
		newReplies := max(int64(0), cur.ReplyCount+replyDelta)
		newLastReplied := max(cur.LastRepliedAt, ts)
		newHot := template.ComputeHotScore(newReplies, cur.LikeCount, cur.CreatedAt, hotGravity)
		if _, err := ds.Collection(circlePostsCollection).UpdateOne(txCtx,
			datastore.Eq("postId", postID),
			datastore.NewMutation().
				Set("replyCount", newReplies).
				Set("lastRepliedAt", newLastReplied).
				Set("hotScore", newHot).
				Set("updatedAt", ts),
			false,
		); err != nil {
			return err
		}
		cur.ReplyCount = newReplies
		cur.LastRepliedAt = newLastReplied
		cur.HotScore = newHot
		cur.UpdatedAt = ts
		updated = fromPostDoc(cur)
		return nil
	})
	return updated, err
}

// SetPostPinned toggles pinned state and writes an immutable mod log.
func (s *CircleStore) SetPostPinned(ctx context.Context, postID string, pinned bool, actorAccountID string, actorUID int64, reason string, now int64) (api.CirclePost, error) {
	action := api.ModActionPin
	if !pinned {
		action = api.ModActionUnpin
	}
	return s.updatePostFlag(ctx, postID, datastore.NewMutation().Set("pinned", pinned), action, actorAccountID, actorUID, reason, "", now, func(d *circlePostDoc) {
		d.Pinned = pinned
	})
}

// SetPostEssence toggles essence state and optional essence category and writes an immutable mod log.
func (s *CircleStore) SetPostEssence(ctx context.Context, postID string, essence bool, category, actorAccountID string, actorUID int64, reason string, now int64) (api.CirclePost, error) {
	action := api.ModActionEssence
	cat := strings.TrimSpace(category)
	if !essence {
		action = api.ModActionUnessence
		cat = ""
	}
	return s.updatePostFlag(ctx, postID, datastore.NewMutation().Set("essence", essence).Set("essenceCategory", cat), action, actorAccountID, actorUID, reason, cat, now, func(d *circlePostDoc) {
		d.Essence = essence
		d.EssenceCategory = cat
	})
}

// SetPostLocked toggles locked state and writes an immutable mod log.
func (s *CircleStore) SetPostLocked(ctx context.Context, postID string, locked bool, actorAccountID string, actorUID int64, reason string, now int64) (api.CirclePost, error) {
	action := api.ModActionLock
	if !locked {
		action = api.ModActionUnlock
	}
	return s.updatePostFlag(ctx, postID, datastore.NewMutation().Set("locked", locked), action, actorAccountID, actorUID, reason, "", now, func(d *circlePostDoc) {
		d.Locked = locked
	})
}

func (s *CircleStore) updatePostFlag(ctx context.Context, postID string, mut datastore.Mutation, action, actorAccountID string, actorUID int64, reason, detail string, now int64, apply func(*circlePostDoc)) (api.CirclePost, error) {
	ds, err := s.ds()
	if err != nil {
		return api.CirclePost{}, err
	}
	ts := s.nowMillis(now)
	var updated api.CirclePost
	err = s.withTx(ctx, func(txCtx context.Context) error {
		var cur circlePostDoc
		if err := ds.Collection(circlePostsCollection).FindOne(txCtx, datastore.Eq("postId", postID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrPostNotFound
			}
			return err
		}
		if _, err := ds.Collection(circlePostsCollection).UpdateOne(txCtx, datastore.Eq("postId", postID), mut.Set("updatedAt", ts), false); err != nil {
			return err
		}
		apply(&cur)
		cur.UpdatedAt = ts
		updated = fromPostDoc(cur)
		return s.appendModLog(txCtx, ds, api.ModLogInput{
			CircleID:       cur.CircleID,
			ActorAccountID: actorAccountID,
			ActorUID:       actorUID,
			Action:         action,
			TargetType:     "post",
			TargetID:       cur.PostID,
			TargetUID:      cur.AuthorUID,
			Reason:         reason,
			Detail:         detail,
			Now:            ts,
		})
	})
	return updated, err
}

// RemovePostByModerator removes a post from its circle, archives it, and appends a public mod log.
func (s *CircleStore) RemovePostByModerator(ctx context.Context, postID, actorAccountID string, actorUID int64, reason string, now int64) error {
	ds, err := s.ds()
	if err != nil {
		return err
	}
	ts := s.nowMillis(now)
	var archived circlePostDoc
	err = s.withTx(ctx, func(txCtx context.Context) error {
		var cur circlePostDoc
		if err := ds.Collection(circlePostsCollection).FindOne(txCtx, datastore.Eq("postId", postID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrPostNotFound
			}
			return err
		}
		if err := s.archivePostTx(txCtx, ds, cur, actorAccountID, reason, ts); err != nil {
			return err
		}
		archived = cur
		return s.appendModLog(txCtx, ds, api.ModLogInput{
			CircleID:       cur.CircleID,
			ActorAccountID: actorAccountID,
			ActorUID:       actorUID,
			Action:         api.ModActionRemovePost,
			TargetType:     "post",
			TargetID:       cur.PostID,
			TargetUID:      cur.AuthorUID,
			Reason:         reason,
			Now:            ts,
		})
	})
	if err != nil {
		return err
	}
	if s.References != nil && len(archived.MediaKeys) > 0 {
		return s.References.Mark(s.detachTx(ctx), "circle-post/"+archived.PostID, "archived")
	}
	return nil
}

// UpsertBan applies a circle-local mute or ban, removing membership on ban, and logs the action.
func (s *CircleStore) UpsertBan(ctx context.Context, in api.BanInput) (api.CircleBan, error) {
	ds, err := s.ds()
	if err != nil {
		return api.CircleBan{}, err
	}
	ts := s.nowMillis(in.Now)
	banID, err := s.newUUID(ts)
	if err != nil {
		return api.CircleBan{}, err
	}
	doc := circleBanDoc{
		BanID:          banID,
		CircleID:       in.CircleID,
		AccountID:      in.TargetAccount,
		UID:            in.TargetUID,
		Kind:           in.Kind,
		Reason:         in.Reason,
		ActorAccountID: in.ActorAccountID,
		ActorUID:       in.ActorUID,
		ExpiresAt:      in.ExpiresAt,
		CreatedAt:      ts,
	}
	err = s.withTx(ctx, func(txCtx context.Context) error {
		keyFilter := datastore.And(
			datastore.Eq("circleId", in.CircleID),
			datastore.Eq("accountId", in.TargetAccount),
		)
		if _, err := ds.Collection(circleBansCollection).ReplaceOne(txCtx, keyFilter, doc, true); err != nil {
			return err
		}
		if in.Kind == api.BanKindBan {
			deleted, delErr := ds.Collection(circleMembersCollection).DeleteOne(txCtx, keyFilter)
			if delErr != nil {
				return delErr
			}
			if deleted > 0 {
				if _, err := ds.Collection(circlesCollection).UpdateOne(txCtx,
					datastore.And(
						datastore.Eq("circleId", in.CircleID),
						datastore.Gt("memberCount", int64(0)),
					),
					datastore.NewMutation().Inc("memberCount", int64(-1)).Set("updatedAt", ts),
					false,
				); err != nil {
					return err
				}
			}
		}
		action := api.ModActionMute
		if in.Kind == api.BanKindBan {
			action = api.ModActionBan
		}
		return s.appendModLog(txCtx, ds, api.ModLogInput{
			CircleID:       in.CircleID,
			ActorAccountID: in.ActorAccountID,
			ActorUID:       in.ActorUID,
			Action:         action,
			TargetType:     "member",
			TargetID:       in.TargetAccount,
			TargetUID:      in.TargetUID,
			Reason:         in.Reason,
			Now:            ts,
		})
	})
	return fromBanDoc(doc), err
}

// LiftBan deletes an active circle-local ban/mute for targetUID and appends a mod log entry.
func (s *CircleStore) LiftBan(ctx context.Context, circleID string, targetUID int64, actorAccountID string, actorUID int64, reason string, now int64) error {
	ds, err := s.ds()
	if err != nil {
		return err
	}
	ts := s.nowMillis(now)
	return s.withTx(ctx, func(txCtx context.Context) error {
		filter := datastore.And(
			datastore.Eq("circleId", circleID),
			datastore.Eq("uid", targetUID),
		)
		var existing circleBanDoc
		if err := ds.Collection(circleBansCollection).FindOne(txCtx, filter, datastore.FindOneOptions{}, &existing); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrBanNotFound
			}
			return err
		}
		if _, err := ds.Collection(circleBansCollection).DeleteOne(txCtx, filter); err != nil {
			return err
		}
		return s.appendModLog(txCtx, ds, api.ModLogInput{
			CircleID:       circleID,
			ActorAccountID: actorAccountID,
			ActorUID:       actorUID,
			Action:         api.ModActionUnban,
			TargetType:     "member",
			TargetID:       existing.AccountID,
			TargetUID:      existing.UID,
			Reason:         reason,
			Detail:         existing.Kind,
			Now:            ts,
		})
	})
}

// ListBans returns active (non-expired) circle bans and mutes for circleID.
func (s *CircleStore) ListBans(ctx context.Context, circleID string, now int64, page, pageSize int) ([]api.CircleBan, int64, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, 0, err
	}
	ts := s.nowMillis(now)
	page, pageSize = normalizePage(page, pageSize)
	filter := datastore.And(
		datastore.Eq("circleId", circleID),
		datastore.Or(
			datastore.Eq("expiresAt", int64(0)),
			datastore.Exists("expiresAt", false),
			datastore.Gt("expiresAt", ts),
		),
	)
	col := ds.Collection(circleBansCollection)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []circleBanDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	rows := make([]api.CircleBan, 0, len(docs))
	for _, doc := range docs {
		rows = append(rows, fromBanDoc(doc))
	}
	return rows, total, nil
}

// ActiveBan returns the active ban or mute for accountID in circleID if unexpired.
func (s *CircleStore) ActiveBan(ctx context.Context, circleID, accountID string, now int64) (api.CircleBan, bool, error) {
	ds, err := s.ds()
	if err != nil {
		return api.CircleBan{}, false, err
	}
	ts := s.nowMillis(now)
	var doc circleBanDoc
	err = ds.Collection(circleBansCollection).FindOne(ctx, datastore.And(
		datastore.Eq("circleId", circleID),
		datastore.Eq("accountId", accountID),
	), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.CircleBan{}, false, nil
	}
	if err != nil {
		return api.CircleBan{}, false, err
	}
	if doc.ExpiresAt > 0 && doc.ExpiresAt <= ts {
		return api.CircleBan{}, false, nil
	}
	return fromBanDoc(doc), true, nil
}

// ListModLogs returns the immutable paginated public moderation audit log for circleID.
func (s *CircleStore) ListModLogs(ctx context.Context, circleID string, page, pageSize int) ([]api.ModLog, int64, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	filter := datastore.Eq("circleId", circleID)
	col := ds.Collection(circleModLogsCollection)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []modLogDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("logId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	rows := make([]api.ModLog, 0, len(docs))
	for _, doc := range docs {
		rows = append(rows, fromModLogDoc(doc))
	}
	return rows, total, nil
}

// CheckIn performs an idempotent per-calendar-day check-in, awarding EXP and auto-promoting ranks.
func (s *CircleStore) CheckIn(ctx context.Context, in api.CheckinInput) (api.CheckinOutcome, error) {
	ds, err := s.ds()
	if err != nil {
		return api.CheckinOutcome{}, err
	}
	ts := s.nowMillis(in.Now)
	var outcome api.CheckinOutcome
	err = s.withTx(ctx, func(txCtx context.Context) error {
		var circle circleDoc
		if err := ds.Collection(circlesCollection).FindOne(txCtx, datastore.Eq("circleId", in.CircleID), datastore.FindOneOptions{}, &circle); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrCircleNotFound
			}
			return err
		}
		var mem memberDoc
		if err := ds.Collection(circleMembersCollection).FindOne(txCtx, datastore.And(
			datastore.Eq("circleId", in.CircleID),
			datastore.Eq("accountId", in.AccountID),
		), datastore.FindOneOptions{}, &mem); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotMember
			}
			return err
		}
		ladder := config.EffectiveLadder(fromRankTierDocs(circle.RankLadder), in.DefaultLadder)

		if mem.LastCheckinDay == in.DayKey {
			lvl, title := config.ResolveRank(mem.Exp, ladder)
			outcome = api.CheckinOutcome{
				CircleID:         in.CircleID,
				AccountID:        in.AccountID,
				DayKey:           in.DayKey,
				AlreadyCheckedIn: true,
				ExpAwarded:       0,
				TotalExp:         mem.Exp,
				StreakDays:       mem.StreakDays,
				TotalCheckins:    mem.TotalCheckins,
				RankLevel:        lvl,
				RankTitle:        title,
				Promoted:         false,
				CheckedInAt:      mem.UpdatedAt,
			}
			return nil
		}

		newStreak := 1
		if mem.LastCheckinDay == in.YesterdayKey && mem.StreakDays > 0 {
			newStreak = mem.StreakDays + 1
		}
		bonusDays := min(max(0, newStreak-1), max(0, in.MaxStreakBonusDays))
		awarded := max(int64(1), in.BaseExp) + int64(bonusDays)*max(int64(0), in.StreakBonusExp)

		insErr := ds.Collection(circleCheckinsCollection).InsertOne(txCtx, checkinDoc{
			CircleID:   in.CircleID,
			AccountID:  in.AccountID,
			UID:        in.UID,
			DayKey:     in.DayKey,
			ExpAwarded: awarded,
			StreakDays: newStreak,
			CreatedAt:  ts,
		})
		if insErr != nil {
			if errors.Is(insErr, datastore.ErrDuplicateKey) {
				lvl, title := config.ResolveRank(mem.Exp, ladder)
				outcome = api.CheckinOutcome{
					CircleID:         in.CircleID,
					AccountID:        in.AccountID,
					DayKey:           in.DayKey,
					AlreadyCheckedIn: true,
					ExpAwarded:       0,
					TotalExp:         mem.Exp,
					StreakDays:       mem.StreakDays,
					TotalCheckins:    mem.TotalCheckins,
					RankLevel:        lvl,
					RankTitle:        title,
					Promoted:         false,
					CheckedInAt:      mem.UpdatedAt,
				}
				return nil
			}
			return insErr
		}

		oldLevel, _ := config.ResolveRank(mem.Exp, ladder)
		newExp := mem.Exp + awarded
		newLevel, newTitle := config.ResolveRank(newExp, ladder)
		newTotal := mem.TotalCheckins + 1

		if _, err := ds.Collection(circleMembersCollection).UpdateOne(txCtx,
			datastore.And(
				datastore.Eq("circleId", in.CircleID),
				datastore.Eq("accountId", in.AccountID),
			),
			datastore.NewMutation().
				Set("exp", newExp).
				Set("rankLevel", newLevel).
				Set("rankTitle", newTitle).
				Set("streakDays", newStreak).
				Set("totalCheckins", newTotal).
				Set("lastCheckinDay", in.DayKey).
				Set("updatedAt", ts),
			false,
		); err != nil {
			return err
		}
		outcome = api.CheckinOutcome{
			CircleID:         in.CircleID,
			AccountID:        in.AccountID,
			DayKey:           in.DayKey,
			AlreadyCheckedIn: false,
			ExpAwarded:       awarded,
			TotalExp:         newExp,
			StreakDays:       newStreak,
			TotalCheckins:    newTotal,
			RankLevel:        newLevel,
			RankTitle:        newTitle,
			Promoted:         newLevel > oldLevel,
			CheckedInAt:      ts,
		}
		return nil
	})
	return outcome, err
}

// SetRankLadder stores a custom rank ladder on circleID and synchronizes member rank titles.
func (s *CircleStore) SetRankLadder(ctx context.Context, circleID string, ladder []api.RankTier, now int64) ([]api.RankTier, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	ts := s.nowMillis(now)
	norm := config.NormalizeRankLadder(ladder)
	err = s.withTx(ctx, func(txCtx context.Context) error {
		res, err := ds.Collection(circlesCollection).UpdateOne(txCtx,
			datastore.Eq("circleId", circleID),
			datastore.NewMutation().Set("rankLadder", toRankTierDocs(norm)).Set("updatedAt", ts),
			false,
		)
		if err != nil {
			return err
		}
		if res.Matched == 0 {
			return api.ErrCircleNotFound
		}
		var members []struct {
			AccountID string `store:"accountId"`
			Exp       int64  `store:"exp"`
		}
		if err := ds.Collection(circleMembersCollection).Find(txCtx,
			datastore.Eq("circleId", circleID),
			datastore.FindOptions{Projection: []string{"accountId", "exp"}},
			&members,
		); err != nil {
			return err
		}
		for _, m := range members {
			lvl, title := config.ResolveRank(m.Exp, norm)
			if _, err := ds.Collection(circleMembersCollection).UpdateOne(txCtx,
				datastore.And(
					datastore.Eq("circleId", circleID),
					datastore.Eq("accountId", m.AccountID),
				),
				datastore.NewMutation().Set("rankLevel", lvl).Set("rankTitle", title),
				false,
			); err != nil {
				return err
			}
		}
		return nil
	})
	return norm, err
}

func (s *CircleStore) publicActiveCircleIDs(ctx context.Context, ds datastore.Store) ([]string, error) {
	var rows []struct {
		CircleID string `store:"circleId"`
	}
	if err := ds.Collection(circlesCollection).Find(ctx, datastore.And(
		datastore.Eq("status", api.CircleStatusActive),
		datastore.Ne("joinMode", api.JoinModeInvitePrivate),
	), datastore.FindOptions{
		Projection: []string{"circleId"},
	}, &rows); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.CircleID != "" {
			ids = append(ids, row.CircleID)
		}
	}
	return ids, nil
}

// ListSpacePosts lists public circle posts authored by q.AuthorAccountID for space.works@1.
func (s *CircleStore) ListSpacePosts(ctx context.Context, q api.SpacePostsQuery) ([]api.CirclePost, bool, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, false, err
	}
	pubIDs, err := s.publicActiveCircleIDs(ctx, ds)
	if err != nil || len(pubIDs) == 0 {
		return []api.CirclePost{}, false, err
	}
	limit := q.Limit
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	clauses := []datastore.Filter{
		datastore.Eq("authorAccountId", q.AuthorAccountID),
		datastore.Eq("status", api.PostStatusActive),
		datastore.In("circleId", pubIDs),
	}
	if q.MinCreatedAt > 0 {
		clauses = append(clauses, datastore.Gte("createdAt", q.MinCreatedAt))
	}
	if q.Query != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Contains("title", q.Query, true),
			datastore.Contains("body", q.Query, true),
		))
	}
	if q.CursorTime > 0 && q.CursorID != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Lt("createdAt", q.CursorTime),
			datastore.And(
				datastore.Eq("createdAt", q.CursorTime),
				datastore.Lt("postId", q.CursorID),
			),
		))
	}
	sortSpec := []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("postId")}
	if q.Sort == "popular" {
		sortSpec = []datastore.SortField{datastore.Desc("replyCount"), datastore.Desc("createdAt"), datastore.Desc("postId")}
	}
	var docs []circlePostDoc
	if err := ds.Collection(circlePostsCollection).Find(ctx, datastore.And(clauses...), datastore.FindOptions{
		Sort:  sortSpec,
		Limit: int64(limit + 1),
	}, &docs); err != nil {
		return nil, false, err
	}
	rows := make([]api.CirclePost, 0, len(docs))
	for _, doc := range docs {
		rows = append(rows, fromPostDoc(doc))
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	return rows, hasMore, nil
}

// CountSpacePosts counts public circle posts authored by q.AuthorAccountID for space.works@1.
func (s *CircleStore) CountSpacePosts(ctx context.Context, q api.SpacePostsQuery) (int64, error) {
	ds, err := s.ds()
	if err != nil {
		return 0, err
	}
	pubIDs, err := s.publicActiveCircleIDs(ctx, ds)
	if err != nil || len(pubIDs) == 0 {
		return 0, err
	}
	clauses := []datastore.Filter{
		datastore.Eq("authorAccountId", q.AuthorAccountID),
		datastore.Eq("status", api.PostStatusActive),
		datastore.In("circleId", pubIDs),
	}
	if q.MinCreatedAt > 0 {
		clauses = append(clauses, datastore.Gte("createdAt", q.MinCreatedAt))
	}
	if q.Query != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Contains("title", q.Query, true),
			datastore.Contains("body", q.Query, true),
		))
	}
	return ds.Collection(circlePostsCollection).Count(ctx, datastore.And(clauses...))
}

// ListPostsByTagIDs lists active posts in public active circles tagged with any of q.TagIDs for tags.content-sources@1.
func (s *CircleStore) ListPostsByTagIDs(ctx context.Context, q content.TagContentQuery) ([]api.CirclePost, bool, error) {
	if len(q.TagIDs) == 0 {
		return []api.CirclePost{}, false, nil
	}
	ds, err := s.ds()
	if err != nil {
		return nil, false, err
	}
	pubIDs, err := s.publicActiveCircleIDs(ctx, ds)
	if err != nil || len(pubIDs) == 0 {
		return []api.CirclePost{}, false, err
	}
	limit := q.Limit
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	clauses := []datastore.Filter{
		datastore.Eq("status", api.PostStatusActive),
		datastore.In("circleId", pubIDs),
		datastore.In("tagIds", q.TagIDs),
	}
	if len(q.BlockedAuthors) > 0 {
		clauses = append(clauses, datastore.Nin("authorAccountId", q.BlockedAuthors))
	}
	if len(q.BlockedTagIDs) > 0 {
		clauses = append(clauses, datastore.Nin("tagIds", q.BlockedTagIDs))
	}
	if q.HasCursor && q.BeforeTime > 0 {
		clauses = append(clauses, datastore.Or(
			datastore.Lt("createdAt", q.BeforeTime),
			datastore.And(
				datastore.Eq("createdAt", q.BeforeTime),
				datastore.Lt("postId", q.BeforeID),
			),
		))
	}
	sortSpec := []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("postId")}
	if q.Sort == "hot" {
		sortSpec = []datastore.SortField{datastore.Desc("hotScore"), datastore.Desc("createdAt"), datastore.Desc("postId")}
	}
	var docs []circlePostDoc
	if err := ds.Collection(circlePostsCollection).Find(ctx, datastore.And(clauses...), datastore.FindOptions{
		Sort:  sortSpec,
		Limit: int64(limit + 1),
	}, &docs); err != nil {
		return nil, false, err
	}
	rows := make([]api.CirclePost, 0, len(docs))
	for _, doc := range docs {
		rows = append(rows, fromPostDoc(doc))
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	return rows, hasMore, nil
}

// CountPostsByTagIDs counts active posts in public active circles tagged with any of tagIDs for tags.content-sources@1.
func (s *CircleStore) CountPostsByTagIDs(ctx context.Context, tagIDs []int64) (int64, error) {
	if len(tagIDs) == 0 {
		return 0, nil
	}
	ds, err := s.ds()
	if err != nil {
		return 0, err
	}
	pubIDs, err := s.publicActiveCircleIDs(ctx, ds)
	if err != nil || len(pubIDs) == 0 {
		return 0, err
	}
	return ds.Collection(circlePostsCollection).Count(ctx, datastore.And(
		datastore.Eq("status", api.PostStatusActive),
		datastore.In("circleId", pubIDs),
		datastore.In("tagIds", tagIDs),
	))
}

// ListFeedPosts exposes public circle posts authored by q.AuthorAccountIDs for future feed.sources@1 wiring (M2).
func (s *CircleStore) ListFeedPosts(ctx context.Context, q content.FeedQuery) ([]content.FeedItem, bool, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, false, err
	}
	if len(q.AuthorAccountIDs) == 0 {
		return []content.FeedItem{}, false, nil
	}
	pubIDs, err := s.publicActiveCircleIDs(ctx, ds)
	if err != nil || len(pubIDs) == 0 {
		return []content.FeedItem{}, false, err
	}
	limit := q.Limit
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	clauses := []datastore.Filter{
		datastore.In("authorAccountId", q.AuthorAccountIDs),
		datastore.Eq("status", api.PostStatusActive),
		datastore.In("circleId", pubIDs),
	}
	if q.HasCursor {
		clauses = append(clauses, datastore.Or(
			datastore.Lt("createdAt", q.BeforeCreatedAt),
			datastore.And(
				datastore.Eq("createdAt", q.BeforeCreatedAt),
				datastore.Lt("postId", q.BeforeID),
			),
		))
	}
	var docs []circlePostDoc
	if err := ds.Collection(circlePostsCollection).Find(ctx, datastore.And(clauses...), datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("postId")},
		Limit: int64(limit + 1),
	}, &docs); err != nil {
		return nil, false, err
	}
	items := make([]content.FeedItem, 0, len(docs))
	for _, doc := range docs {
		var cover string
		if len(doc.MediaKeys) > 0 {
			cover = doc.MediaKeys[0]
		}
		items = append(items, content.FeedItem{
			Kind:            "circle_post",
			ID:              doc.PostID,
			Title:           doc.Title,
			Summary:         summarizeText(doc.Body, 200),
			CoverURL:        cover,
			AuthorAccountID: doc.AuthorAccountID,
			AuthorUID:       doc.AuthorUID,
			Partition:       doc.CircleID,
			CreatedAt:       doc.CreatedAt,
			Extra: map[string]any{
				"circleId":      doc.CircleID,
				"flairId":       doc.FlairID,
				"replyCount":    doc.ReplyCount,
				"lastRepliedAt": doc.LastRepliedAt,
			},
		})
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	return items, hasMore, nil
}

// SearchLocalPosts performs fallback search across public circle posts for future search.sources@1 wiring (M2).
func (s *CircleStore) SearchLocalPosts(ctx context.Context, q content.SearchFallbackQuery) ([]content.SearchItem, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	pubIDs, err := s.publicActiveCircleIDs(ctx, ds)
	if err != nil || len(pubIDs) == 0 {
		return []content.SearchItem{}, err
	}
	limit := q.Limit
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	clauses := []datastore.Filter{
		datastore.Eq("status", api.PostStatusActive),
		datastore.In("circleId", pubIDs),
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Contains("title", kw, true),
			datastore.Contains("body", kw, true),
		))
	}
	if q.AuthorUID != nil {
		clauses = append(clauses, datastore.Eq("authorUid", *q.AuthorUID))
	}
	if q.Partition != "" {
		clauses = append(clauses, datastore.Eq("circleId", q.Partition))
	}
	if q.PublishedFrom != nil {
		clauses = append(clauses, datastore.Gte("createdAt", *q.PublishedFrom))
	}
	if q.PublishedTo != nil {
		clauses = append(clauses, datastore.Lte("createdAt", *q.PublishedTo))
	}
	sortSpec := []datastore.SortField{datastore.Desc("hotScore"), datastore.Desc("createdAt")}
	if q.SortBy == "latest" {
		sortSpec = []datastore.SortField{datastore.Desc("createdAt")}
	}
	var docs []circlePostDoc
	if err := ds.Collection(circlePostsCollection).Find(ctx, datastore.And(clauses...), datastore.FindOptions{
		Sort:  sortSpec,
		Limit: int64(limit),
	}, &docs); err != nil {
		return nil, err
	}
	items := make([]content.SearchItem, 0, len(docs))
	for _, doc := range docs {
		var cover string
		if len(doc.MediaKeys) > 0 {
			cover = doc.MediaKeys[0]
		}
		items = append(items, content.SearchItem{
			Kind:            "circle_post",
			ID:              doc.PostID,
			Title:           doc.Title,
			Snippet:         summarizeText(doc.Body, 200),
			CoverURL:        cover,
			AuthorAccountID: doc.AuthorAccountID,
			AuthorUID:       doc.AuthorUID,
			Partition:       doc.CircleID,
			Views:           doc.ViewCount,
			PublishedAt:     doc.CreatedAt,
			Score:           doc.HotScore,
		})
	}
	return items, nil
}

// ModerationSnapshot captures an immutable preview of a circle post for moderation.targets@1 (M3).
func (s *CircleStore) ModerationSnapshot(ctx context.Context, postID string) (content.ModerationSnapshot, bool, error) {
	ds, err := s.ds()
	if err != nil {
		return content.ModerationSnapshot{}, false, err
	}
	var doc circlePostDoc
	err = ds.Collection(circlePostsCollection).FindOne(ctx, datastore.Eq("postId", postID), datastore.FindOneOptions{}, &doc)
	if err == nil {
		return content.ModerationSnapshot{
			TargetType:      "circle_post",
			TargetID:        doc.PostID,
			AuthorAccountID: doc.AuthorAccountID,
			AuthorUID:       doc.AuthorUID,
			Title:           doc.Title,
			Body:            doc.Body,
			MediaKeys:       slices.Clone(doc.MediaKeys),
			Status:          doc.Status,
			CreatedAt:       doc.CreatedAt,
		}, true, nil
	}
	if !errors.Is(err, datastore.ErrNotFound) {
		return content.ModerationSnapshot{}, false, err
	}
	var rem removedPostDoc
	err = ds.Collection(removedPostsCollection).FindOne(ctx, datastore.Eq("postId", postID), datastore.FindOneOptions{}, &rem)
	if errors.Is(err, datastore.ErrNotFound) {
		return content.ModerationSnapshot{}, false, nil
	}
	if err != nil {
		return content.ModerationSnapshot{}, false, err
	}
	return content.ModerationSnapshot{
		TargetType:      "circle_post",
		TargetID:        rem.Snapshot.PostID,
		AuthorAccountID: rem.Snapshot.AuthorAccountID,
		AuthorUID:       rem.Snapshot.AuthorUID,
		Title:           rem.Snapshot.Title,
		Body:            rem.Snapshot.Body,
		MediaKeys:       slices.Clone(rem.Snapshot.MediaKeys),
		Status:          api.PostStatusRemoved,
		CreatedAt:       rem.Snapshot.CreatedAt,
	}, true, nil
}

// ModerationRemove removes a reported circle post into archive for moderation.targets@1 (M3).
func (s *CircleStore) ModerationRemove(ctx context.Context, postID, moderatorID, reason string) error {
	return s.RemovePostByModerator(ctx, postID, moderatorID, 0, reason, s.nowMillis(0))
}

// ModerationRestore restores a previously removed circle post from archive for moderation.targets@1 (M3).
func (s *CircleStore) ModerationRestore(ctx context.Context, postID, moderatorID, reason string) error {
	ds, err := s.ds()
	if err != nil {
		return err
	}
	ts := s.nowMillis(0)
	return s.withTx(ctx, func(txCtx context.Context) error {
		var rem removedPostDoc
		if err := ds.Collection(removedPostsCollection).FindOne(txCtx, datastore.Eq("postId", postID), datastore.FindOneOptions{}, &rem); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrPostNotRemoved
			}
			return err
		}
		restored := rem.Snapshot
		restored.Status = api.PostStatusActive
		restored.UpdatedAt = ts
		if _, err := ds.Collection(circlePostsCollection).ReplaceOne(txCtx, datastore.Eq("postId", postID), restored, true); err != nil {
			return err
		}
		if _, err := ds.Collection(removedPostsCollection).DeleteOne(txCtx, datastore.Eq("postId", postID)); err != nil {
			return err
		}
		if _, err := ds.Collection(circlesCollection).UpdateOne(txCtx,
			datastore.Eq("circleId", restored.CircleID),
			datastore.NewMutation().Inc("postCount", int64(1)).Set("updatedAt", ts),
			false,
		); err != nil {
			return err
		}
		return s.appendModLog(txCtx, ds, api.ModLogInput{
			CircleID:       restored.CircleID,
			ActorAccountID: moderatorID,
			Action:         api.ModActionRestorePost,
			TargetType:     "post",
			TargetID:       restored.PostID,
			TargetUID:      restored.AuthorUID,
			Reason:         reason,
			Now:            ts,
		})
	})
}

// FetchSyndication builds RSS/Atom/JSON Feed entries for a public active circle (syndication.sources@1, M4).
func (s *CircleStore) FetchSyndication(ctx context.Context, circleRef string, limit int) (content.SyndicationFeedMeta, []content.SyndicationItem, bool, error) {
	circle, err := s.GetCircle(ctx, strings.TrimSpace(circleRef))
	if errors.Is(err, api.ErrCircleNotFound) {
		return content.SyndicationFeedMeta{}, nil, false, nil
	}
	if err != nil {
		return content.SyndicationFeedMeta{}, nil, false, err
	}
	if circle.Status != api.CircleStatusActive || circle.JoinMode == api.JoinModeInvitePrivate {
		return content.SyndicationFeedMeta{}, nil, false, nil
	}
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	posts, _, err := s.ListPosts(ctx, api.ListPostsQuery{
		CircleID: circle.CircleID,
		Sort:     api.PostSortLatest,
		Page:     1,
		PageSize: limit,
	})
	if err != nil {
		return content.SyndicationFeedMeta{}, nil, false, err
	}
	meta := content.SyndicationFeedMeta{
		Title:       circle.Name,
		Description: circle.Description,
		LinkPath:    "/circles/" + circle.CircleID,
	}
	items := make([]content.SyndicationItem, 0, len(posts))
	for _, p := range posts {
		items = append(items, content.SyndicationItem{
			ID:        p.PostID,
			Title:     p.Title,
			Summary:   summarizeText(p.Body, 240),
			LinkPath:  "/circle-posts/" + p.PostID,
			CreatedAt: p.CreatedAt,
			UpdatedAt: p.UpdatedAt,
		})
	}
	return meta, items, true, nil
}

// ExportAccountData exports circles owned, memberships, posts, join requests, and check-ins for accountID.
func (s *CircleStore) ExportAccountData(ctx context.Context, accountID string) (api.ExportBundle, error) {
	ds, err := s.ds()
	if err != nil {
		return api.ExportBundle{}, err
	}
	bundle := api.ExportBundle{
		Circles:      []api.Circle{},
		Memberships:  []api.Member{},
		Posts:        []api.CirclePost{},
		JoinRequests: []api.JoinRequest{},
		Checkins:     []api.CheckinRecord{},
	}

	var circleDocs []circleDoc
	if err := ds.Collection(circlesCollection).Find(ctx, datastore.Eq("ownerAccountId", accountID), datastore.FindOptions{}, &circleDocs); err != nil {
		return api.ExportBundle{}, err
	}
	for _, d := range circleDocs {
		bundle.Circles = append(bundle.Circles, fromCircleDoc(d))
	}

	var memberDocs []memberDoc
	if err := ds.Collection(circleMembersCollection).Find(ctx, datastore.Eq("accountId", accountID), datastore.FindOptions{}, &memberDocs); err != nil {
		return api.ExportBundle{}, err
	}
	for _, d := range memberDocs {
		bundle.Memberships = append(bundle.Memberships, fromMemberDoc(d))
	}

	var postDocs []circlePostDoc
	if err := ds.Collection(circlePostsCollection).Find(ctx, datastore.Eq("authorAccountId", accountID), datastore.FindOptions{}, &postDocs); err != nil {
		return api.ExportBundle{}, err
	}
	for _, d := range postDocs {
		bundle.Posts = append(bundle.Posts, fromPostDoc(d))
	}

	var reqDocs []joinRequestDoc
	if err := ds.Collection(circleJoinRequestCollection).Find(ctx, datastore.Eq("accountId", accountID), datastore.FindOptions{}, &reqDocs); err != nil {
		return api.ExportBundle{}, err
	}
	for _, d := range reqDocs {
		bundle.JoinRequests = append(bundle.JoinRequests, fromJoinRequestDoc(d))
	}

	var checkinDocs []checkinDoc
	if err := ds.Collection(circleCheckinsCollection).Find(ctx, datastore.Eq("accountId", accountID), datastore.FindOptions{}, &checkinDocs); err != nil {
		return api.ExportBundle{}, err
	}
	for _, d := range checkinDocs {
		bundle.Checkins = append(bundle.Checkins, fromCheckinDoc(d))
	}
	return bundle, nil
}

// CleanupAccountData removes pending join requests, check-ins, non-owner memberships, and scrubs private circles on account deletion.
func (s *CircleStore) CleanupAccountData(ctx context.Context, accountID string) error {
	ds, err := s.ds()
	if err != nil {
		return err
	}
	ts := s.nowMillis(0)
	return s.withTx(ctx, func(txCtx context.Context) error {
		if _, err := ds.Collection(circleJoinRequestCollection).DeleteMany(txCtx, datastore.Eq("accountId", accountID)); err != nil {
			return err
		}
		if _, err := ds.Collection(circleCheckinsCollection).DeleteMany(txCtx, datastore.Eq("accountId", accountID)); err != nil {
			return err
		}
		nonOwnerFilter := datastore.And(
			datastore.Eq("accountId", accountID),
			datastore.Ne("role", api.RoleOwner),
		)
		var memberships []struct {
			CircleID string `store:"circleId"`
		}
		if err := ds.Collection(circleMembersCollection).Find(txCtx, nonOwnerFilter, datastore.FindOptions{
			Projection: []string{"circleId"},
		}, &memberships); err != nil {
			return err
		}
		if len(memberships) > 0 {
			if _, err := ds.Collection(circleMembersCollection).DeleteMany(txCtx, nonOwnerFilter); err != nil {
				return err
			}
			for _, m := range memberships {
				if _, err := ds.Collection(circlesCollection).UpdateOne(txCtx,
					datastore.And(
						datastore.Eq("circleId", m.CircleID),
						datastore.Gt("memberCount", int64(0)),
					),
					datastore.NewMutation().Inc("memberCount", int64(-1)).Set("updatedAt", ts),
					false,
				); err != nil {
					return err
				}
			}
		}
		_, err = ds.Collection(circlePostsCollection).UpdateMany(txCtx,
			datastore.Eq("authorAccountId", accountID),
			datastore.NewMutation().Unset("ipRegion"),
		)
		return err
	})
}

func summarizeText(body string, maxRunes int) string {
	trimmed := strings.TrimSpace(body)
	runes := []rune(trimmed)
	if len(runes) <= maxRunes {
		return trimmed
	}
	return string(runes[:maxRunes])
}
