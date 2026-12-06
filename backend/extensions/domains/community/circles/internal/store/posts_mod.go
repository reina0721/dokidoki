package store

import (
	"context"
	"errors"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/internal/template"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// CreateFlair adds a new sub-flair with optional structured post template fields.
func (s *CircleStore) CreateFlair(ctx context.Context, in api.CreateFlairInput) (api.Flair, error) {
	db, err := s.database()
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
			cnt, countErr := db.Collection(circleFlairsCollection).CountDocuments(txCtx, bson.M{"circleId": in.CircleID})
			if countErr != nil {
				return countErr
			}
			if cnt >= int64(in.MaxFlairsPerCircle) {
				return api.ErrFlairLimitReached
			}
		}
		_, insErr := db.Collection(circleFlairsCollection).InsertOne(txCtx, doc)
		return insErr
	})
	return fromFlairDoc(doc), err
}

// GetFlair fetches a flair owned by circleID.
func (s *CircleStore) GetFlair(ctx context.Context, circleID, flairID string) (api.Flair, error) {
	db, err := s.database()
	if err != nil {
		return api.Flair{}, err
	}
	var doc flairDoc
	err = db.Collection(circleFlairsCollection).FindOne(ctx, bson.M{"circleId": circleID, "flairId": flairID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Flair{}, api.ErrFlairNotFound
	}
	if err != nil {
		return api.Flair{}, err
	}
	return fromFlairDoc(doc), nil
}

// ListFlairs lists all flairs for circleID ordered by sortOrder ASC, createdAt ASC.
func (s *CircleStore) ListFlairs(ctx context.Context, circleID string) ([]api.Flair, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	cursor, err := db.Collection(circleFlairsCollection).Find(ctx, bson.M{"circleId": circleID},
		options.Find().SetSort(bson.D{{Key: "sortOrder", Value: 1}, {Key: "createdAt", Value: 1}}),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate decoded flair rows.
		_ = cursor.Close(ctx)
	}()
	rows := make([]api.Flair, 0)
	for cursor.Next(ctx) {
		var doc flairDoc
		if err := cursor.Decode(&doc); err != nil {
			return nil, err
		}
		rows = append(rows, fromFlairDoc(doc))
	}
	return rows, cursor.Err()
}

// UpdateFlair mutates a flair's metadata or templateFields.
func (s *CircleStore) UpdateFlair(ctx context.Context, in api.UpdateFlairInput) (api.Flair, error) {
	db, err := s.database()
	if err != nil {
		return api.Flair{}, err
	}
	ts := s.nowMillis(in.Now)
	var cur flairDoc
	err = db.Collection(circleFlairsCollection).FindOne(ctx, bson.M{"circleId": in.CircleID, "flairId": in.FlairID}).Decode(&cur)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Flair{}, api.ErrFlairNotFound
	}
	if err != nil {
		return api.Flair{}, err
	}
	set := bson.M{"updatedAt": ts}
	if in.Name != nil {
		set["name"] = *in.Name
		cur.Name = *in.Name
	}
	if in.Description != nil {
		set["description"] = *in.Description
		cur.Description = *in.Description
	}
	if in.Color != nil {
		set["color"] = *in.Color
		cur.Color = *in.Color
	}
	if in.SortOrder != nil {
		set["sortOrder"] = *in.SortOrder
		cur.SortOrder = *in.SortOrder
	}
	if in.TemplateFieldsSet {
		docs := toTemplateFieldDocs(in.TemplateFields)
		set["templateFields"] = docs
		cur.TemplateFields = docs
	}
	cur.UpdatedAt = ts
	if _, err := db.Collection(circleFlairsCollection).UpdateOne(ctx, bson.M{"circleId": in.CircleID, "flairId": in.FlairID}, bson.M{"$set": set}); err != nil {
		return api.Flair{}, err
	}
	return fromFlairDoc(cur), nil
}

// DeleteFlair removes a flair from circleID.
func (s *CircleStore) DeleteFlair(ctx context.Context, circleID, flairID string) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	res, err := db.Collection(circleFlairsCollection).DeleteOne(ctx, bson.M{"circleId": circleID, "flairId": flairID})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return api.ErrFlairNotFound
	}
	return nil
}

// CreatePost persists a new forum post, attaches media references, and increments circle postCount.
func (s *CircleStore) CreatePost(ctx context.Context, in api.CreatePostInput) (api.CirclePost, error) {
	db, err := s.database()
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
	err = s.withTx(ctx, func(txCtx context.Context) error {
		if _, insErr := db.Collection(circlePostsCollection).InsertOne(txCtx, toPostDoc(post)); insErr != nil {
			return insErr
		}
		if status == api.PostStatusActive {
			if _, updErr := db.Collection(circlesCollection).UpdateOne(txCtx,
				bson.M{"circleId": in.CircleID},
				bson.M{"$inc": bson.M{"postCount": 1}, "$set": bson.M{"updatedAt": ts}},
			); updErr != nil {
				return updErr
			}
		}
		return s.syncPostAssets(txCtx, in.AuthorAccountID, postID, nil, post.MediaKeys)
	})
	return post, err
}

// GetPost fetches a post by postId.
func (s *CircleStore) GetPost(ctx context.Context, postID string) (api.CirclePost, error) {
	db, err := s.database()
	if err != nil {
		return api.CirclePost{}, err
	}
	var doc circlePostDoc
	err = db.Collection(circlePostsCollection).FindOne(ctx, bson.M{"postId": postID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.CirclePost{}, api.ErrPostNotFound
	}
	if err != nil {
		return api.CirclePost{}, err
	}
	return fromPostDoc(doc), nil
}

// BatchGetPosts retrieves multiple circle posts by postId.
func (s *CircleStore) BatchGetPosts(ctx context.Context, postIDs []string) (map[string]api.CirclePost, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	if len(postIDs) == 0 {
		return map[string]api.CirclePost{}, nil
	}
	cursor, err := db.Collection(circlePostsCollection).Find(ctx, bson.M{"postId": bson.M{"$in": postIDs}})
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate decoded post records.
		_ = cursor.Close(ctx)
	}()
	out := make(map[string]api.CirclePost, len(postIDs))
	for cursor.Next(ctx) {
		var doc circlePostDoc
		if err := cursor.Decode(&doc); err != nil {
			return nil, err
		}
		p := fromPostDoc(doc)
		out[p.PostID] = p
	}
	return out, cursor.Err()
}

// ListPosts queries circle posts using the dual-mode forum compound indexes
// (last_replied / latest / hot) with optional flairId and essenceOnly filters.
func (s *CircleStore) ListPosts(ctx context.Context, q api.ListPostsQuery) ([]api.CirclePost, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePage(q.Page, q.PageSize)
	filter := bson.M{
		"circleId": q.CircleID,
		"status":   api.PostStatusActive,
	}
	if q.FlairID != "" {
		filter["flairId"] = q.FlairID
	}
	if q.EssenceOnly {
		filter["essence"] = true
	}
	if q.EssenceCategory != "" {
		filter["essenceCategory"] = q.EssenceCategory
	}
	if q.Query != "" {
		rx := bson.M{"$regex": regexp.QuoteMeta(q.Query), "$options": "i"}
		filter["$or"] = []bson.M{{"title": rx}, {"body": rx}}
	}

	var sortSpec bson.D
	switch q.Sort {
	case api.PostSortLatest:
		sortSpec = bson.D{{Key: "pinned", Value: -1}, {Key: "createdAt", Value: -1}, {Key: "postId", Value: -1}}
	case api.PostSortHot:
		sortSpec = bson.D{{Key: "pinned", Value: -1}, {Key: "hotScore", Value: -1}, {Key: "postId", Value: -1}}
	default:
		if q.EssenceOnly && q.Sort == "" {
			sortSpec = bson.D{{Key: "createdAt", Value: -1}, {Key: "postId", Value: -1}}
		} else {
			sortSpec = bson.D{{Key: "pinned", Value: -1}, {Key: "lastRepliedAt", Value: -1}, {Key: "postId", Value: -1}}
		}
	}

	col := db.Collection(circlePostsCollection)
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	cursor, err := col.Find(ctx, filter, options.Find().
		SetSort(sortSpec).
		SetSkip(int64((page-1)*pageSize)).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate decoded post rows.
		_ = cursor.Close(ctx)
	}()
	rows := make([]api.CirclePost, 0, pageSize)
	for cursor.Next(ctx) {
		var doc circlePostDoc
		if err := cursor.Decode(&doc); err != nil {
			return nil, 0, err
		}
		rows = append(rows, fromPostDoc(doc))
	}
	return rows, total, cursor.Err()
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
	db, err := s.database()
	if err != nil {
		return api.EssenceListing{}, err
	}
	cursor, err := db.Collection(circlePostsCollection).Find(ctx,
		bson.M{"circleId": q.CircleID, "status": api.PostStatusActive, "essence": true, "essenceCategory": bson.M{"$ne": ""}},
		options.Find().SetProjection(bson.M{"essenceCategory": 1}),
	)
	if err != nil {
		return api.EssenceListing{}, err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate decoded essence categories.
		_ = cursor.Close(ctx)
	}()
	catSet := make(map[string]struct{})
	for cursor.Next(ctx) {
		var row struct {
			EssenceCategory string `bson:"essenceCategory"`
		}
		if err := cursor.Decode(&row); err != nil {
			return api.EssenceListing{}, err
		}
		if row.EssenceCategory != "" {
			catSet[row.EssenceCategory] = struct{}{}
		}
	}
	if err := cursor.Err(); err != nil {
		return api.EssenceListing{}, err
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
	db, err := s.database()
	if err != nil {
		return api.CirclePost{}, err
	}
	ts := s.nowMillis(in.Now)
	var updated api.CirclePost
	err = s.withTx(ctx, func(txCtx context.Context) error {
		var cur circlePostDoc
		if err := db.Collection(circlePostsCollection).FindOne(txCtx, bson.M{"postId": in.PostID}).Decode(&cur); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrPostNotFound
			}
			return err
		}
		if cur.AuthorAccountID != in.ActorAccountID {
			return api.ErrForbidden
		}
		set := bson.M{"updatedAt": ts}
		if in.FlairID != nil {
			set["flairId"] = *in.FlairID
			cur.FlairID = *in.FlairID
		}
		if in.Title != nil {
			set["title"] = *in.Title
			cur.Title = *in.Title
		}
		if in.Body != nil {
			set["body"] = *in.Body
			cur.Body = *in.Body
		}
		if in.TemplateValuesSet {
			cloned := maps.Clone(in.TemplateValues)
			set["templateValues"] = cloned
			cur.TemplateValues = cloned
		}
		if in.Flagged != nil {
			set["flagged"] = *in.Flagged
			cur.Flagged = *in.Flagged
		}
		if in.MediaKeysSet {
			if err := s.syncPostAssets(txCtx, in.ActorAccountID, cur.PostID, cur.MediaKeys, in.MediaKeys); err != nil {
				return err
			}
			cur.MediaKeys = slices.Clone(in.MediaKeys)
			set["mediaKeys"] = cur.MediaKeys
		}
		cur.UpdatedAt = ts
		if _, err := db.Collection(circlePostsCollection).UpdateOne(txCtx, bson.M{"postId": in.PostID}, bson.M{"$set": set}); err != nil {
			return err
		}
		updated = fromPostDoc(cur)
		return nil
	})
	return updated, err
}

// DeletePostByAuthor archives an author's own post into removed-circle-posts.
func (s *CircleStore) DeletePostByAuthor(ctx context.Context, postID, actorAccountID string, now int64) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	ts := s.nowMillis(now)
	return s.withTx(ctx, func(txCtx context.Context) error {
		var cur circlePostDoc
		if err := db.Collection(circlePostsCollection).FindOne(txCtx, bson.M{"postId": postID}).Decode(&cur); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrPostNotFound
			}
			return err
		}
		if cur.AuthorAccountID != actorAccountID {
			return api.ErrForbidden
		}
		return s.archivePostTx(txCtx, db, cur, actorAccountID, "author_deleted", ts)
	})
}

func (s *CircleStore) archivePostTx(txCtx context.Context, db *mongo.Database, cur circlePostDoc, actorAccountID, reason string, ts int64) error {
	if _, err := db.Collection(removedPostsCollection).ReplaceOne(txCtx,
		bson.M{"postId": cur.PostID},
		removedPostDoc{
			PostID:       cur.PostID,
			CircleID:     cur.CircleID,
			Snapshot:     cur,
			RemovedBy:    actorAccountID,
			RemoveReason: reason,
			RemovedAt:    ts,
			MediaKeys:    slices.Clone(cur.MediaKeys),
		},
		options.Replace().SetUpsert(true),
	); err != nil {
		return err
	}
	if _, err := db.Collection(circlePostsCollection).DeleteOne(txCtx, bson.M{"postId": cur.PostID}); err != nil {
		return err
	}
	if cur.Status == api.PostStatusActive {
		if _, err := db.Collection(circlesCollection).UpdateOne(txCtx,
			bson.M{"circleId": cur.CircleID, "postCount": bson.M{"$gt": 0}},
			bson.M{"$inc": bson.M{"postCount": -1}, "$set": bson.M{"updatedAt": ts}},
		); err != nil {
			return err
		}
	}
	if s.References != nil && len(cur.MediaKeys) > 0 {
		if err := s.References.Mark(txCtx, "circle-post/"+cur.PostID, "archived"); err != nil {
			return err
		}
	}
	return nil
}

// BumpLastReplied advances lastRepliedAt, optionally increments replyCount, and recomputes hotScore.
func (s *CircleStore) BumpLastReplied(ctx context.Context, postID string, replyDelta int64, repliedAt int64, hotGravity float64) (api.CirclePost, error) {
	db, err := s.database()
	if err != nil {
		return api.CirclePost{}, err
	}
	ts := s.nowMillis(repliedAt)
	var updated api.CirclePost
	err = s.withTx(ctx, func(txCtx context.Context) error {
		var cur circlePostDoc
		if err := db.Collection(circlePostsCollection).FindOne(txCtx, bson.M{"postId": postID, "status": api.PostStatusActive}).Decode(&cur); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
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
		if _, err := db.Collection(circlePostsCollection).UpdateOne(txCtx, bson.M{"postId": postID}, bson.M{
			"$set": bson.M{
				"replyCount":    newReplies,
				"lastRepliedAt": newLastReplied,
				"hotScore":      newHot,
				"updatedAt":     ts,
			},
		}); err != nil {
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
	return s.updatePostFlag(ctx, postID, bson.M{"pinned": pinned}, action, actorAccountID, actorUID, reason, "", now, func(d *circlePostDoc) {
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
	return s.updatePostFlag(ctx, postID, bson.M{"essence": essence, "essenceCategory": cat}, action, actorAccountID, actorUID, reason, cat, now, func(d *circlePostDoc) {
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
	return s.updatePostFlag(ctx, postID, bson.M{"locked": locked}, action, actorAccountID, actorUID, reason, "", now, func(d *circlePostDoc) {
		d.Locked = locked
	})
}

func (s *CircleStore) updatePostFlag(ctx context.Context, postID string, fields bson.M, action, actorAccountID string, actorUID int64, reason, detail string, now int64, apply func(*circlePostDoc)) (api.CirclePost, error) {
	db, err := s.database()
	if err != nil {
		return api.CirclePost{}, err
	}
	ts := s.nowMillis(now)
	var updated api.CirclePost
	err = s.withTx(ctx, func(txCtx context.Context) error {
		var cur circlePostDoc
		if err := db.Collection(circlePostsCollection).FindOne(txCtx, bson.M{"postId": postID}).Decode(&cur); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrPostNotFound
			}
			return err
		}
		fields["updatedAt"] = ts
		if _, err := db.Collection(circlePostsCollection).UpdateOne(txCtx, bson.M{"postId": postID}, bson.M{"$set": fields}); err != nil {
			return err
		}
		apply(&cur)
		cur.UpdatedAt = ts
		updated = fromPostDoc(cur)
		return s.appendModLog(txCtx, db, api.ModLogInput{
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
	db, err := s.database()
	if err != nil {
		return err
	}
	ts := s.nowMillis(now)
	return s.withTx(ctx, func(txCtx context.Context) error {
		var cur circlePostDoc
		if err := db.Collection(circlePostsCollection).FindOne(txCtx, bson.M{"postId": postID}).Decode(&cur); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrPostNotFound
			}
			return err
		}
		if err := s.archivePostTx(txCtx, db, cur, actorAccountID, reason, ts); err != nil {
			return err
		}
		return s.appendModLog(txCtx, db, api.ModLogInput{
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
}

// UpsertBan applies a circle-local mute or ban, removing membership on ban, and logs the action.
func (s *CircleStore) UpsertBan(ctx context.Context, in api.BanInput) (api.CircleBan, error) {
	db, err := s.database()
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
		if _, err := db.Collection(circleBansCollection).ReplaceOne(txCtx,
			bson.M{"circleId": in.CircleID, "accountId": in.TargetAccount},
			doc,
			options.Replace().SetUpsert(true),
		); err != nil {
			return err
		}
		if in.Kind == api.BanKindBan {
			res, delErr := db.Collection(circleMembersCollection).DeleteOne(txCtx, bson.M{"circleId": in.CircleID, "accountId": in.TargetAccount})
			if delErr != nil {
				return delErr
			}
			if res.DeletedCount > 0 {
				if _, err := db.Collection(circlesCollection).UpdateOne(txCtx,
					bson.M{"circleId": in.CircleID, "memberCount": bson.M{"$gt": 0}},
					bson.M{"$inc": bson.M{"memberCount": -1}, "$set": bson.M{"updatedAt": ts}},
				); err != nil {
					return err
				}
			}
		}
		action := api.ModActionMute
		if in.Kind == api.BanKindBan {
			action = api.ModActionBan
		}
		return s.appendModLog(txCtx, db, api.ModLogInput{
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
	db, err := s.database()
	if err != nil {
		return err
	}
	ts := s.nowMillis(now)
	return s.withTx(ctx, func(txCtx context.Context) error {
		var existing circleBanDoc
		if err := db.Collection(circleBansCollection).FindOne(txCtx, bson.M{"circleId": circleID, "uid": targetUID}).Decode(&existing); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrBanNotFound
			}
			return err
		}
		if _, err := db.Collection(circleBansCollection).DeleteOne(txCtx, bson.M{"circleId": circleID, "uid": targetUID}); err != nil {
			return err
		}
		return s.appendModLog(txCtx, db, api.ModLogInput{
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
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	ts := s.nowMillis(now)
	page, pageSize = normalizePage(page, pageSize)
	filter := bson.M{
		"circleId": circleID,
		"$or": []bson.M{
			{"expiresAt": int64(0)},
			{"expiresAt": bson.M{"$exists": false}},
			{"expiresAt": bson.M{"$gt": ts}},
		},
	}
	col := db.Collection(circleBansCollection)
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	cursor, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: -1}}).
		SetSkip(int64((page-1)*pageSize)).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate decoded ban entries.
		_ = cursor.Close(ctx)
	}()
	rows := make([]api.CircleBan, 0, pageSize)
	for cursor.Next(ctx) {
		var doc circleBanDoc
		if err := cursor.Decode(&doc); err != nil {
			return nil, 0, err
		}
		rows = append(rows, fromBanDoc(doc))
	}
	return rows, total, cursor.Err()
}

// ActiveBan returns the active ban or mute for accountID in circleID if unexpired.
func (s *CircleStore) ActiveBan(ctx context.Context, circleID, accountID string, now int64) (api.CircleBan, bool, error) {
	db, err := s.database()
	if err != nil {
		return api.CircleBan{}, false, err
	}
	ts := s.nowMillis(now)
	var doc circleBanDoc
	err = db.Collection(circleBansCollection).FindOne(ctx, bson.M{"circleId": circleID, "accountId": accountID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	filter := bson.M{"circleId": circleID}
	col := db.Collection(circleModLogsCollection)
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	cursor, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "logId", Value: -1}}).
		SetSkip(int64((page-1)*pageSize)).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate decoded mod log entries.
		_ = cursor.Close(ctx)
	}()
	rows := make([]api.ModLog, 0, pageSize)
	for cursor.Next(ctx) {
		var doc modLogDoc
		if err := cursor.Decode(&doc); err != nil {
			return nil, 0, err
		}
		rows = append(rows, fromModLogDoc(doc))
	}
	return rows, total, cursor.Err()
}

// CheckIn performs an idempotent per-calendar-day check-in, awarding EXP and auto-promoting ranks.
func (s *CircleStore) CheckIn(ctx context.Context, in api.CheckinInput) (api.CheckinOutcome, error) {
	db, err := s.database()
	if err != nil {
		return api.CheckinOutcome{}, err
	}
	ts := s.nowMillis(in.Now)
	var outcome api.CheckinOutcome
	err = s.withTx(ctx, func(txCtx context.Context) error {
		var circle circleDoc
		if err := db.Collection(circlesCollection).FindOne(txCtx, bson.M{"circleId": in.CircleID}).Decode(&circle); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrCircleNotFound
			}
			return err
		}
		var mem memberDoc
		if err := db.Collection(circleMembersCollection).FindOne(txCtx, bson.M{"circleId": in.CircleID, "accountId": in.AccountID}).Decode(&mem); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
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

		_, insErr := db.Collection(circleCheckinsCollection).InsertOne(txCtx, checkinDoc{
			CircleID:   in.CircleID,
			AccountID:  in.AccountID,
			UID:        in.UID,
			DayKey:     in.DayKey,
			ExpAwarded: awarded,
			StreakDays: newStreak,
			CreatedAt:  ts,
		})
		if insErr != nil {
			if mongo.IsDuplicateKeyError(insErr) {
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

		if _, err := db.Collection(circleMembersCollection).UpdateOne(txCtx,
			bson.M{"circleId": in.CircleID, "accountId": in.AccountID},
			bson.M{"$set": bson.M{
				"exp":            newExp,
				"rankLevel":      newLevel,
				"rankTitle":      newTitle,
				"streakDays":     newStreak,
				"totalCheckins":  newTotal,
				"lastCheckinDay": in.DayKey,
				"updatedAt":      ts,
			}},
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
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	ts := s.nowMillis(now)
	norm := config.NormalizeRankLadder(ladder)
	err = s.withTx(ctx, func(txCtx context.Context) error {
		res, err := db.Collection(circlesCollection).UpdateOne(txCtx,
			bson.M{"circleId": circleID},
			bson.M{"$set": bson.M{"rankLadder": toRankTierDocs(norm), "updatedAt": ts}},
		)
		if err != nil {
			return err
		}
		if res.MatchedCount == 0 {
			return api.ErrCircleNotFound
		}
		cursor, err := db.Collection(circleMembersCollection).Find(txCtx, bson.M{"circleId": circleID},
			options.Find().SetProjection(bson.M{"accountId": 1, "exp": 1}),
		)
		if err != nil {
			return err
		}
		defer func() {
			// Cursor close errors on read completion do not invalidate member rank updates.
			_ = cursor.Close(txCtx)
		}()
		var members []struct {
			AccountID string `bson:"accountId"`
			Exp       int64  `bson:"exp"`
		}
		for cursor.Next(txCtx) {
			var m struct {
				AccountID string `bson:"accountId"`
				Exp       int64  `bson:"exp"`
			}
			if err := cursor.Decode(&m); err != nil {
				return err
			}
			members = append(members, m)
		}
		if err := cursor.Err(); err != nil {
			return err
		}
		for _, m := range members {
			lvl, title := config.ResolveRank(m.Exp, norm)
			if _, err := db.Collection(circleMembersCollection).UpdateOne(txCtx,
				bson.M{"circleId": circleID, "accountId": m.AccountID},
				bson.M{"$set": bson.M{"rankLevel": lvl, "rankTitle": title}},
			); err != nil {
				return err
			}
		}
		return nil
	})
	return norm, err
}

func (s *CircleStore) publicActiveCircleIDs(ctx context.Context, db *mongo.Database) ([]string, error) {
	cursor, err := db.Collection(circlesCollection).Find(ctx,
		bson.M{"status": api.CircleStatusActive, "joinMode": bson.M{"$ne": api.JoinModeInvitePrivate}},
		options.Find().SetProjection(bson.M{"circleId": 1}),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate collected public circle IDs.
		_ = cursor.Close(ctx)
	}()
	ids := make([]string, 0)
	for cursor.Next(ctx) {
		var row struct {
			CircleID string `bson:"circleId"`
		}
		if err := cursor.Decode(&row); err != nil {
			return nil, err
		}
		if row.CircleID != "" {
			ids = append(ids, row.CircleID)
		}
	}
	return ids, cursor.Err()
}

// ListSpacePosts lists public circle posts authored by q.AuthorAccountID for space.works@1.
func (s *CircleStore) ListSpacePosts(ctx context.Context, q api.SpacePostsQuery) ([]api.CirclePost, bool, error) {
	db, err := s.database()
	if err != nil {
		return nil, false, err
	}
	pubIDs, err := s.publicActiveCircleIDs(ctx, db)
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
	filter := bson.M{
		"authorAccountId": q.AuthorAccountID,
		"status":          api.PostStatusActive,
		"circleId":        bson.M{"$in": pubIDs},
	}
	if q.MinCreatedAt > 0 {
		filter["createdAt"] = bson.M{"$gte": q.MinCreatedAt}
	}
	if q.Query != "" {
		rx := bson.M{"$regex": regexp.QuoteMeta(q.Query), "$options": "i"}
		filter["$or"] = []bson.M{{"title": rx}, {"body": rx}}
	}
	if q.CursorTime > 0 && q.CursorID != "" {
		filter["$and"] = []bson.M{{
			"$or": []bson.M{
				{"createdAt": bson.M{"$lt": q.CursorTime}},
				{"createdAt": q.CursorTime, "postId": bson.M{"$lt": q.CursorID}},
			},
		}}
	}
	sortSpec := bson.D{{Key: "createdAt", Value: -1}, {Key: "postId", Value: -1}}
	if q.Sort == "popular" {
		sortSpec = bson.D{{Key: "replyCount", Value: -1}, {Key: "createdAt", Value: -1}, {Key: "postId", Value: -1}}
	}
	cursor, err := db.Collection(circlePostsCollection).Find(ctx, filter,
		options.Find().SetSort(sortSpec).SetLimit(int64(limit+1)),
	)
	if err != nil {
		return nil, false, err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate decoded space posts.
		_ = cursor.Close(ctx)
	}()
	rows := make([]api.CirclePost, 0, limit+1)
	for cursor.Next(ctx) {
		var doc circlePostDoc
		if err := cursor.Decode(&doc); err != nil {
			return nil, false, err
		}
		rows = append(rows, fromPostDoc(doc))
	}
	if err := cursor.Err(); err != nil {
		return nil, false, err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	return rows, hasMore, nil
}

// CountSpacePosts counts public circle posts authored by q.AuthorAccountID for space.works@1.
func (s *CircleStore) CountSpacePosts(ctx context.Context, q api.SpacePostsQuery) (int64, error) {
	db, err := s.database()
	if err != nil {
		return 0, err
	}
	pubIDs, err := s.publicActiveCircleIDs(ctx, db)
	if err != nil || len(pubIDs) == 0 {
		return 0, err
	}
	filter := bson.M{
		"authorAccountId": q.AuthorAccountID,
		"status":          api.PostStatusActive,
		"circleId":        bson.M{"$in": pubIDs},
	}
	if q.MinCreatedAt > 0 {
		filter["createdAt"] = bson.M{"$gte": q.MinCreatedAt}
	}
	if q.Query != "" {
		rx := bson.M{"$regex": regexp.QuoteMeta(q.Query), "$options": "i"}
		filter["$or"] = []bson.M{{"title": rx}, {"body": rx}}
	}
	return db.Collection(circlePostsCollection).CountDocuments(ctx, filter)
}

// ListFeedPosts exposes public circle posts authored by q.AuthorAccountIDs for future feed.sources@1 wiring (M2).
func (s *CircleStore) ListFeedPosts(ctx context.Context, q content.FeedQuery) ([]content.FeedItem, bool, error) {
	db, err := s.database()
	if err != nil {
		return nil, false, err
	}
	if len(q.AuthorAccountIDs) == 0 {
		return []content.FeedItem{}, false, nil
	}
	pubIDs, err := s.publicActiveCircleIDs(ctx, db)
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
	filter := bson.M{
		"authorAccountId": bson.M{"$in": q.AuthorAccountIDs},
		"status":          api.PostStatusActive,
		"circleId":        bson.M{"$in": pubIDs},
	}
	if q.HasCursor {
		filter["$or"] = []bson.M{
			{"createdAt": bson.M{"$lt": q.BeforeCreatedAt}},
			{"createdAt": q.BeforeCreatedAt, "postId": bson.M{"$lt": q.BeforeID}},
		}
	}
	cursor, err := db.Collection(circlePostsCollection).Find(ctx, filter,
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "postId", Value: -1}}).SetLimit(int64(limit+1)),
	)
	if err != nil {
		return nil, false, err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate decoded feed posts.
		_ = cursor.Close(ctx)
	}()
	items := make([]content.FeedItem, 0, limit+1)
	for cursor.Next(ctx) {
		var doc circlePostDoc
		if err := cursor.Decode(&doc); err != nil {
			return nil, false, err
		}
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
	if err := cursor.Err(); err != nil {
		return nil, false, err
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	return items, hasMore, nil
}

// SearchLocalPosts performs fallback search across public circle posts for future search.sources@1 wiring (M2).
func (s *CircleStore) SearchLocalPosts(ctx context.Context, q content.SearchFallbackQuery) ([]content.SearchItem, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	pubIDs, err := s.publicActiveCircleIDs(ctx, db)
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
	filter := bson.M{
		"status":   api.PostStatusActive,
		"circleId": bson.M{"$in": pubIDs},
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		rx := bson.M{"$regex": regexp.QuoteMeta(kw), "$options": "i"}
		filter["$or"] = []bson.M{{"title": rx}, {"body": rx}}
	}
	if q.AuthorUID != nil {
		filter["authorUid"] = *q.AuthorUID
	}
	if q.Partition != "" {
		filter["circleId"] = q.Partition
	}
	if q.PublishedFrom != nil || q.PublishedTo != nil {
		rng := bson.M{}
		if q.PublishedFrom != nil {
			rng["$gte"] = *q.PublishedFrom
		}
		if q.PublishedTo != nil {
			rng["$lte"] = *q.PublishedTo
		}
		filter["createdAt"] = rng
	}
	sortSpec := bson.D{{Key: "hotScore", Value: -1}, {Key: "createdAt", Value: -1}}
	if q.SortBy == "latest" {
		sortSpec = bson.D{{Key: "createdAt", Value: -1}}
	}
	cursor, err := db.Collection(circlePostsCollection).Find(ctx, filter,
		options.Find().SetSort(sortSpec).SetLimit(int64(limit)),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate decoded search results.
		_ = cursor.Close(ctx)
	}()
	items := make([]content.SearchItem, 0, limit)
	for cursor.Next(ctx) {
		var doc circlePostDoc
		if err := cursor.Decode(&doc); err != nil {
			return nil, err
		}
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
	return items, cursor.Err()
}

// ModerationSnapshot captures an immutable preview of a circle post for moderation.targets@1 (M3).
func (s *CircleStore) ModerationSnapshot(ctx context.Context, postID string) (content.ModerationSnapshot, bool, error) {
	db, err := s.database()
	if err != nil {
		return content.ModerationSnapshot{}, false, err
	}
	var doc circlePostDoc
	err = db.Collection(circlePostsCollection).FindOne(ctx, bson.M{"postId": postID}).Decode(&doc)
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
	if !errors.Is(err, mongo.ErrNoDocuments) {
		return content.ModerationSnapshot{}, false, err
	}
	var rem removedPostDoc
	err = db.Collection(removedPostsCollection).FindOne(ctx, bson.M{"postId": postID}).Decode(&rem)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
	db, err := s.database()
	if err != nil {
		return err
	}
	ts := s.nowMillis(0)
	return s.withTx(ctx, func(txCtx context.Context) error {
		var rem removedPostDoc
		if err := db.Collection(removedPostsCollection).FindOne(txCtx, bson.M{"postId": postID}).Decode(&rem); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrPostNotRemoved
			}
			return err
		}
		restored := rem.Snapshot
		restored.Status = api.PostStatusActive
		restored.UpdatedAt = ts
		if _, err := db.Collection(circlePostsCollection).ReplaceOne(txCtx,
			bson.M{"postId": postID},
			restored,
			options.Replace().SetUpsert(true),
		); err != nil {
			return err
		}
		if _, err := db.Collection(removedPostsCollection).DeleteOne(txCtx, bson.M{"postId": postID}); err != nil {
			return err
		}
		if _, err := db.Collection(circlesCollection).UpdateOne(txCtx,
			bson.M{"circleId": restored.CircleID},
			bson.M{"$inc": bson.M{"postCount": 1}, "$set": bson.M{"updatedAt": ts}},
		); err != nil {
			return err
		}
		return s.appendModLog(txCtx, db, api.ModLogInput{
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
	db, err := s.database()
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

	cCur, err := db.Collection(circlesCollection).Find(ctx, bson.M{"ownerAccountId": accountID})
	if err != nil {
		return api.ExportBundle{}, err
	}
	defer func() {
		// Cursor close errors on export read completion do not invalidate exported circles.
		_ = cCur.Close(ctx)
	}()
	for cCur.Next(ctx) {
		var d circleDoc
		if err := cCur.Decode(&d); err != nil {
			return api.ExportBundle{}, err
		}
		bundle.Circles = append(bundle.Circles, fromCircleDoc(d))
	}
	if err := cCur.Err(); err != nil {
		return api.ExportBundle{}, err
	}

	mCur, err := db.Collection(circleMembersCollection).Find(ctx, bson.M{"accountId": accountID})
	if err != nil {
		return api.ExportBundle{}, err
	}
	defer func() {
		// Cursor close errors on export read completion do not invalidate exported memberships.
		_ = mCur.Close(ctx)
	}()
	for mCur.Next(ctx) {
		var d memberDoc
		if err := mCur.Decode(&d); err != nil {
			return api.ExportBundle{}, err
		}
		bundle.Memberships = append(bundle.Memberships, fromMemberDoc(d))
	}
	if err := mCur.Err(); err != nil {
		return api.ExportBundle{}, err
	}

	pCur, err := db.Collection(circlePostsCollection).Find(ctx, bson.M{"authorAccountId": accountID})
	if err != nil {
		return api.ExportBundle{}, err
	}
	defer func() {
		// Cursor close errors on export read completion do not invalidate exported posts.
		_ = pCur.Close(ctx)
	}()
	for pCur.Next(ctx) {
		var d circlePostDoc
		if err := pCur.Decode(&d); err != nil {
			return api.ExportBundle{}, err
		}
		bundle.Posts = append(bundle.Posts, fromPostDoc(d))
	}
	if err := pCur.Err(); err != nil {
		return api.ExportBundle{}, err
	}

	rCur, err := db.Collection(circleJoinRequestCollection).Find(ctx, bson.M{"accountId": accountID})
	if err != nil {
		return api.ExportBundle{}, err
	}
	defer func() {
		// Cursor close errors on export read completion do not invalidate exported join requests.
		_ = rCur.Close(ctx)
	}()
	for rCur.Next(ctx) {
		var d joinRequestDoc
		if err := rCur.Decode(&d); err != nil {
			return api.ExportBundle{}, err
		}
		bundle.JoinRequests = append(bundle.JoinRequests, fromJoinRequestDoc(d))
	}
	if err := rCur.Err(); err != nil {
		return api.ExportBundle{}, err
	}

	kCur, err := db.Collection(circleCheckinsCollection).Find(ctx, bson.M{"accountId": accountID})
	if err != nil {
		return api.ExportBundle{}, err
	}
	defer func() {
		// Cursor close errors on export read completion do not invalidate exported checkins.
		_ = kCur.Close(ctx)
	}()
	for kCur.Next(ctx) {
		var d checkinDoc
		if err := kCur.Decode(&d); err != nil {
			return api.ExportBundle{}, err
		}
		bundle.Checkins = append(bundle.Checkins, fromCheckinDoc(d))
	}
	return bundle, kCur.Err()
}

// CleanupAccountData removes pending join requests, check-ins, non-owner memberships, and scrubs private circles on account deletion.
func (s *CircleStore) CleanupAccountData(ctx context.Context, accountID string) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	ts := s.nowMillis(0)
	return s.withTx(ctx, func(txCtx context.Context) error {
		if _, err := db.Collection(circleJoinRequestCollection).DeleteMany(txCtx, bson.M{"accountId": accountID}); err != nil {
			return err
		}
		if _, err := db.Collection(circleCheckinsCollection).DeleteMany(txCtx, bson.M{"accountId": accountID}); err != nil {
			return err
		}
		cur, err := db.Collection(circleMembersCollection).Find(txCtx, bson.M{"accountId": accountID, "role": bson.M{"$ne": api.RoleOwner}})
		if err != nil {
			return err
		}
		defer func() {
			// Cursor close errors on cleanup read completion do not invalidate membership cleanup.
			_ = cur.Close(txCtx)
		}()
		var circleIDs []string
		for cur.Next(txCtx) {
			var d struct {
				CircleID string `bson:"circleId"`
			}
			if err := cur.Decode(&d); err != nil {
				return err
			}
			circleIDs = append(circleIDs, d.CircleID)
		}
		if err := cur.Err(); err != nil {
			return err
		}
		if len(circleIDs) > 0 {
			if _, err := db.Collection(circleMembersCollection).DeleteMany(txCtx, bson.M{"accountId": accountID, "role": bson.M{"$ne": api.RoleOwner}}); err != nil {
				return err
			}
			for _, cid := range circleIDs {
				if _, err := db.Collection(circlesCollection).UpdateOne(txCtx,
					bson.M{"circleId": cid, "memberCount": bson.M{"$gt": 0}},
					bson.M{"$inc": bson.M{"memberCount": -1}, "$set": bson.M{"updatedAt": ts}},
				); err != nil {
					return err
				}
			}
		}
		_, err = db.Collection(circlePostsCollection).UpdateMany(txCtx,
			bson.M{"authorAccountId": accountID},
			bson.M{"$unset": bson.M{"ipRegion": ""}},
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
