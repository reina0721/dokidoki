package store

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

const (
	maxThreadAncestorDepth = 64
	maxThreadDescendants   = 50
	maxThreadScanReplies   = 500
)

func (s *CommentStore) ListReplies(ctx context.Context, q api.ReplyListQuery) ([]api.Comment, *api.ReplyCursor, bool, error) {
	db, err := s.database()
	if err != nil {
		return nil, nil, false, err
	}
	col := db.Collection("video-comments", options.Collection().SetReadPreference(readpref.SecondaryPreferred()))
	var root commentDoc
	if err := col.FindOne(ctx, bson.M{"commentId": q.RootCommentID}).Decode(&root); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, nil, false, api.ErrNotFound
		}
		return nil, nil, false, err
	}
	if root.RootCommentID != "" {
		return nil, nil, false, api.ErrNotRootComment
	}
	tt, tid := effectiveTarget(root)
	if s.Targets != nil && s.Targets.Has(tt) {
		if _, rErr := s.resolveTarget(ctx, tt, tid, q.ViewerAccountID, q.UnlockToken); rErr != nil {
			return nil, nil, false, rErr
		}
	}

	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	andClauses := bson.A{
		bson.M{"rootCommentId": q.RootCommentID},
		publicModerationFilter(q.ViewerAccountID),
	}
	blockedAuthors, textMatch := s.viewerBlockingRules(ctx, q.ViewerAccountID)
	if len(blockedAuthors) > 0 {
		andClauses = append(andClauses, bson.M{"accountId": bson.M{"$nin": blockedAuthors}})
	}
	if q.AfterCommentID != "" {
		andClauses = append(andClauses, bson.M{"$or": bson.A{
			bson.M{"createdAt": bson.M{"$gt": q.AfterCreatedAt}},
			bson.M{"createdAt": q.AfterCreatedAt, "commentId": bson.M{"$gt": q.AfterCommentID}},
		}})
	}

	cur, err := col.Find(ctx, bson.M{"$and": andClauses}, options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: int32(1)}, {Key: "commentId", Value: int32(1)}}).
		SetLimit(int64(limit + 1)))
	if err != nil {
		return nil, nil, false, err
	}
	defer cur.Close(ctx)
	var docs []commentDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, nil, false, err
	}

	hasMore := len(docs) > limit
	if hasMore {
		docs = docs[:limit]
	}

	kept := make([]commentDoc, 0, len(docs))
	for _, d := range docs {
		if textMatch != nil && textMatch(d.Text) {
			continue
		}
		kept = append(kept, d)
	}

	out := make([]api.Comment, 0, len(kept))
	for _, d := range kept {
		out = append(out, toAPIComment(d))
	}
	s.hydrateComments(ctx, db, out, q.ViewerAccountID)

	var nextCursor *api.ReplyCursor
	if hasMore && len(docs) > 0 {
		last := docs[len(docs)-1]
		nextCursor = &api.ReplyCursor{CreatedAt: last.CreatedAt, CommentID: last.CommentID}
	}
	return out, nextCursor, hasMore, nil
}

func (s *CommentStore) GetThread(ctx context.Context, commentID, viewerAccountID, unlockToken string) (api.ThreadResult, error) {
	db, err := s.database()
	if err != nil {
		return api.ThreadResult{}, err
	}
	col := db.Collection("video-comments", options.Collection().SetReadPreference(readpref.SecondaryPreferred()))
	var focus commentDoc
	if err := col.FindOne(ctx, bson.M{"commentId": commentID}).Decode(&focus); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.ThreadResult{}, api.ErrNotFound
		}
		return api.ThreadResult{}, err
	}
	focusStatus := effectiveModerationStatus(focus.ModerationStatus)
	if focusStatus != api.ModerationApproved && !(focusStatus == api.ModerationPending && viewerAccountID != "" && focus.AuthorAccountID == viewerAccountID) {
		return api.ThreadResult{}, api.ErrNotFound
	}
	tt, tid := effectiveTarget(focus)
	if s.Targets != nil && s.Targets.Has(tt) {
		if _, rErr := s.resolveTarget(ctx, tt, tid, viewerAccountID, unlockToken); rErr != nil {
			return api.ThreadResult{}, rErr
		}
	}

	rootID := focus.CommentID
	if focus.RootCommentID != "" {
		rootID = focus.RootCommentID
	}

	// Load all replies under rootID (bounded) plus the root document itself so ancestor
	// and descendant walks execute in memory with only 2 DB queries total.
	var rootDoc commentDoc
	hasRoot := false
	if focus.RootCommentID == "" {
		rootDoc = focus
		hasRoot = true
	} else {
		if err := col.FindOne(ctx, bson.M{"commentId": rootID}).Decode(&rootDoc); err == nil {
			hasRoot = true
		} else if !errors.Is(err, mongo.ErrNoDocuments) {
			return api.ThreadResult{}, err
		}
	}

	blockedAuthors, textMatch := s.viewerBlockingRules(ctx, viewerAccountID)
	replyClauses := bson.A{
		bson.M{"rootCommentId": rootID},
		publicModerationFilter(viewerAccountID),
	}
	if len(blockedAuthors) > 0 {
		replyClauses = append(replyClauses, bson.M{"accountId": bson.M{"$nin": blockedAuthors}})
	}
	cur, err := col.Find(ctx, bson.M{"$and": replyClauses}, options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: int32(1)}, {Key: "commentId", Value: int32(1)}}).
		SetLimit(maxThreadScanReplies))
	if err != nil {
		return api.ThreadResult{}, err
	}
	defer cur.Close(ctx)
	var allReplies []commentDoc
	if err := cur.All(ctx, &allReplies); err != nil {
		return api.ThreadResult{}, err
	}

	byID := make(map[string]commentDoc, len(allReplies)+2)
	childrenByParent := make(map[string][]commentDoc, len(allReplies))
	if hasRoot {
		byID[rootDoc.CommentID] = rootDoc
	}
	byID[focus.CommentID] = focus
	for _, r := range allReplies {
		if textMatch != nil && textMatch(r.Text) {
			continue
		}
		byID[r.CommentID] = r
		childrenByParent[r.ParentCommentID] = append(childrenByParent[r.ParentCommentID], r)
	}

	var chain []commentDoc
	seen := make(map[string]struct{})
	appendUnique := func(d commentDoc) {
		if _, dup := seen[d.CommentID]; dup {
			return
		}
		seen[d.CommentID] = struct{}{}
		chain = append(chain, d)
	}

	if focus.RootCommentID == "" {
		appendUnique(focus)
		for _, r := range allReplies {
			if textMatch != nil && textMatch(r.Text) {
				continue
			}
			appendUnique(r)
			if len(chain) >= maxThreadDescendants+1 {
				break
			}
		}
	} else {
		// Walk ancestors from focus up to root.
		var ancestors []commentDoc
		walkSeen := map[string]struct{}{focus.CommentID: {}}
		parentID := focus.ParentCommentID
		for depth := 0; parentID != "" && depth < maxThreadAncestorDepth; depth++ {
			if _, loop := walkSeen[parentID]; loop {
				break
			}
			walkSeen[parentID] = struct{}{}
			p, ok := byID[parentID]
			if !ok {
				break
			}
			ancestors = append(ancestors, p)
			if p.RootCommentID == "" {
				break
			}
			parentID = p.ParentCommentID
		}
		slices.Reverse(ancestors)
		if hasRoot {
			appendUnique(rootDoc)
		}
		for _, a := range ancestors {
			appendUnique(a)
		}
		appendUnique(focus)

		// Collect transitive descendants of focus in chronological order (BFS).
		queue := []string{focus.CommentID}
		descendantsAdded := 0
		for len(queue) > 0 && descendantsAdded < maxThreadDescendants {
			curID := queue[0]
			queue = queue[1:]
			for _, child := range childrenByParent[curID] {
				if _, dup := seen[child.CommentID]; dup {
					continue
				}
				appendUnique(child)
				descendantsAdded++
				queue = append(queue, child.CommentID)
				if descendantsAdded >= maxThreadDescendants {
					break
				}
			}
		}
	}

	out := make([]api.Comment, 0, len(chain))
	for _, d := range chain {
		out = append(out, toAPIComment(d))
	}
	s.hydrateComments(ctx, db, out, viewerAccountID)
	return api.ThreadResult{
		FocusCommentID: commentID,
		RootCommentID:  rootID,
		Comments:       out,
	}, nil
}

func (s *CommentStore) requireOwnerOrAdmin(ctx context.Context, doc commentDoc, actorAccountID string, isAdmin bool) error {
	if isAdmin {
		return nil
	}
	ownerID := s.resolveCommentOwner(ctx, doc, actorAccountID)
	if ownerID == "" || ownerID != actorAccountID {
		return api.ErrForbidden
	}
	return nil
}

func (s *CommentStore) Pin(ctx context.Context, commentID, actorAccountID string, isAdmin bool, now int64) (api.Comment, error) {
	db, err := s.database()
	if err != nil {
		return api.Comment{}, err
	}
	col := db.Collection("video-comments", options.Collection().SetReadPreference(readpref.Primary()))
	var cur commentDoc
	if err := col.FindOne(ctx, bson.M{"commentId": commentID}).Decode(&cur); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.Comment{}, api.ErrNotFound
		}
		return api.Comment{}, err
	}
	if err := s.requireOwnerOrAdmin(ctx, cur, actorAccountID, isAdmin); err != nil {
		return api.Comment{}, err
	}
	if cur.RootCommentID != "" {
		return api.Comment{}, api.ErrNotRootComment
	}
	if cur.Tombstoned || effectiveModerationStatus(cur.ModerationStatus) != api.ModerationApproved {
		return api.Comment{}, api.ErrCannotModerate
	}

	tt, tid := effectiveTarget(cur)
	var updated commentDoc
	err = s.withTx(ctx, func(tx context.Context) error {
		unpinFilter := bson.M{
			"$and": bson.A{
				targetMatchFilter(tt, tid),
				bson.M{"pinned": true, "commentId": bson.M{"$ne": commentID}},
			},
		}
		if _, uErr := col.UpdateMany(tx, unpinFilter, bson.M{"$set": bson.M{"pinned": false, "updatedAt": now}}); uErr != nil {
			return uErr
		}
		fErr := col.FindOneAndUpdate(
			tx,
			bson.M{"commentId": commentID, "tombstoned": bson.M{"$ne": true}},
			bson.M{"$set": bson.M{"pinned": true, "updatedAt": now}},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&updated)
		if errors.Is(fErr, mongo.ErrNoDocuments) {
			return api.ErrNotFound
		}
		return fErr
	})
	if err != nil {
		return api.Comment{}, err
	}
	out := []api.Comment{toAPIComment(updated)}
	s.hydrateComments(ctx, db, out, actorAccountID)
	return out[0], nil
}

func (s *CommentStore) Unpin(ctx context.Context, commentID, actorAccountID string, isAdmin bool, now int64) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	col := db.Collection("video-comments", options.Collection().SetReadPreference(readpref.Primary()))
	var cur commentDoc
	if err := col.FindOne(ctx, bson.M{"commentId": commentID}).Decode(&cur); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.ErrNotFound
		}
		return err
	}
	if err := s.requireOwnerOrAdmin(ctx, cur, actorAccountID, isAdmin); err != nil {
		return err
	}
	_, err = col.UpdateOne(ctx, bson.M{"commentId": commentID}, bson.M{"$set": bson.M{"pinned": false, "updatedAt": now}})
	return err
}

func (s *CommentStore) Feature(ctx context.Context, commentID, actorAccountID string, isAdmin bool, now int64) (api.Comment, error) {
	db, err := s.database()
	if err != nil {
		return api.Comment{}, err
	}
	col := db.Collection("video-comments", options.Collection().SetReadPreference(readpref.Primary()))
	var cur commentDoc
	if err := col.FindOne(ctx, bson.M{"commentId": commentID}).Decode(&cur); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.Comment{}, api.ErrNotFound
		}
		return api.Comment{}, err
	}
	if err := s.requireOwnerOrAdmin(ctx, cur, actorAccountID, isAdmin); err != nil {
		return api.Comment{}, err
	}
	if cur.Tombstoned || effectiveModerationStatus(cur.ModerationStatus) != api.ModerationApproved {
		return api.Comment{}, api.ErrCannotModerate
	}
	var updated commentDoc
	if err := col.FindOneAndUpdate(
		ctx,
		bson.M{"commentId": commentID, "tombstoned": bson.M{"$ne": true}},
		bson.M{"$set": bson.M{"featured": true, "updatedAt": now}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.Comment{}, api.ErrNotFound
		}
		return api.Comment{}, err
	}
	out := []api.Comment{toAPIComment(updated)}
	s.hydrateComments(ctx, db, out, actorAccountID)
	return out[0], nil
}

func (s *CommentStore) Unfeature(ctx context.Context, commentID, actorAccountID string, isAdmin bool, now int64) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	col := db.Collection("video-comments", options.Collection().SetReadPreference(readpref.Primary()))
	var cur commentDoc
	if err := col.FindOne(ctx, bson.M{"commentId": commentID}).Decode(&cur); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.ErrNotFound
		}
		return err
	}
	if err := s.requireOwnerOrAdmin(ctx, cur, actorAccountID, isAdmin); err != nil {
		return err
	}
	_, err = col.UpdateOne(ctx, bson.M{"commentId": commentID}, bson.M{"$set": bson.M{"featured": false, "updatedAt": now}})
	return err
}

func (s *CommentStore) ListPending(ctx context.Context, q api.PendingListQuery) ([]api.Comment, int64, error) {
	targetType := strings.ToLower(strings.TrimSpace(q.TargetType))
	if targetType == "" {
		targetType = api.DefaultTargetType
	}
	target, err := s.resolveTarget(ctx, targetType, q.TargetRef, q.ActorAccountID, q.UnlockToken)
	if err != nil {
		return nil, 0, err
	}
	if !q.IsAdmin && (target.OwnerAccountID == "" || target.OwnerAccountID != q.ActorAccountID) {
		return nil, 0, api.ErrForbidden
	}
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	filter := bson.M{
		"$and": bson.A{
			targetMatchFilter(target.TargetType, target.TargetID),
			bson.M{"moderationStatus": api.ModerationPending},
		},
	}
	col := db.Collection("video-comments", options.Collection().SetReadPreference(readpref.Primary()))
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Comment{}, 0, nil
	}
	skip := int64((q.Page - 1) * q.PageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: int32(-1)}, {Key: "commentId", Value: int32(-1)}}).
		SetSkip(skip).
		SetLimit(int64(q.PageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	var docs []commentDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Comment, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIComment(d))
	}
	s.hydrateComments(ctx, db, out, q.ActorAccountID)
	return out, total, nil
}

func (s *CommentStore) Approve(ctx context.Context, commentID, actorAccountID string, isAdmin bool, now int64) (api.Comment, error) {
	db, err := s.database()
	if err != nil {
		return api.Comment{}, err
	}
	col := db.Collection("video-comments", options.Collection().SetReadPreference(readpref.Primary()))
	var cur commentDoc
	if err := col.FindOne(ctx, bson.M{"commentId": commentID}).Decode(&cur); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.Comment{}, api.ErrNotFound
		}
		return api.Comment{}, err
	}
	if err := s.requireOwnerOrAdmin(ctx, cur, actorAccountID, isAdmin); err != nil {
		return api.Comment{}, err
	}
	if cur.Tombstoned {
		return api.Comment{}, api.ErrNotFound
	}
	if effectiveModerationStatus(cur.ModerationStatus) != api.ModerationPending {
		return api.Comment{}, api.ErrNotPending
	}

	var updated commentDoc
	err = s.withTx(ctx, func(tx context.Context) error {
		fErr := col.FindOneAndUpdate(
			tx,
			bson.M{"commentId": commentID, "moderationStatus": api.ModerationPending, "tombstoned": bson.M{"$ne": true}},
			bson.M{"$set": bson.M{"moderationStatus": api.ModerationApproved, "updatedAt": now}},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&updated)
		if errors.Is(fErr, mongo.ErrNoDocuments) {
			return api.ErrNotPending
		}
		if fErr != nil {
			return fErr
		}
		if updated.RootCommentID != "" {
			if rErr := s.incrementRootReplyState(tx, col, updated.RootCommentID, updated.IsTargetAuthor); rErr != nil {
				if errors.Is(rErr, api.ErrParentNotFound) {
					return api.ErrNotFound
				}
				return rErr
			}
		}
		return nil
	})
	if err != nil {
		return api.Comment{}, err
	}
	out := []api.Comment{toAPIComment(updated)}
	s.hydrateComments(ctx, db, out, actorAccountID)
	return out[0], nil
}

func (s *CommentStore) Reject(ctx context.Context, commentID, actorAccountID string, isAdmin bool, now int64) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	col := db.Collection("video-comments", options.Collection().SetReadPreference(readpref.Primary()))
	var cur commentDoc
	if err := col.FindOne(ctx, bson.M{"commentId": commentID}).Decode(&cur); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.ErrNotFound
		}
		return err
	}
	if err := s.requireOwnerOrAdmin(ctx, cur, actorAccountID, isAdmin); err != nil {
		return err
	}
	if cur.Tombstoned {
		return api.ErrNotFound
	}
	if effectiveModerationStatus(cur.ModerationStatus) != api.ModerationPending {
		return api.ErrNotPending
	}

	return s.withTx(ctx, func(tx context.Context) error {
		var latest commentDoc
		fErr := col.FindOneAndUpdate(
			tx,
			bson.M{"commentId": commentID, "moderationStatus": api.ModerationPending, "tombstoned": bson.M{"$ne": true}},
			bson.M{"$set": bson.M{"moderationStatus": api.ModerationRejected, "updatedAt": now}},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&latest)
		if errors.Is(fErr, mongo.ErrNoDocuments) {
			return api.ErrNotPending
		}
		if fErr != nil {
			return fErr
		}
		if _, err := db.Collection("removed-video-comments").InsertOne(tx, latest); err != nil && !mongo.IsDuplicateKeyError(err) {
			return err
		}
		return s.detachCommentAssets(tx, latest)
	})
}

func (s *CommentStore) ParagraphCounts(ctx context.Context, targetType, targetRef, viewerAccountID, unlockToken string) (api.ParagraphCountsResult, error) {
	tt := strings.ToLower(strings.TrimSpace(targetType))
	if tt == "" {
		tt = api.DefaultTargetType
	}
	target, err := s.resolveTarget(ctx, tt, targetRef, viewerAccountID, unlockToken)
	if err != nil {
		return api.ParagraphCountsResult{}, err
	}
	db, err := s.database()
	if err != nil {
		return api.ParagraphCountsResult{}, err
	}
	matchFilter := bson.M{
		"$and": bson.A{
			targetMatchFilter(target.TargetType, target.TargetID),
			bson.M{
				"paragraphHash":    bson.M{"$type": "string", "$ne": ""},
				"moderationStatus": bson.M{"$in": bson.A{api.ModerationApproved, "", nil}},
				"tombstoned":       bson.M{"$ne": true},
			},
		},
	}
	pipeline := bson.A{
		bson.M{"$match": matchFilter},
		bson.M{"$group": bson.M{
			"_id":   "$paragraphHash",
			"count": bson.M{"$sum": int64(1)},
		}},
	}
	col := db.Collection("video-comments", options.Collection().SetReadPreference(readpref.SecondaryPreferred()))
	cur, err := col.Aggregate(ctx, pipeline)
	if err != nil {
		return api.ParagraphCountsResult{}, err
	}
	defer cur.Close(ctx)
	counts := make(map[string]int64)
	for cur.Next(ctx) {
		var row struct {
			Hash  string `bson:"_id"`
			Count int64  `bson:"count"`
		}
		if err := cur.Decode(&row); err != nil {
			return api.ParagraphCountsResult{}, err
		}
		if row.Hash != "" && row.Count > 0 {
			counts[row.Hash] = row.Count
		}
	}
	if err := cur.Err(); err != nil {
		return api.ParagraphCountsResult{}, err
	}
	return api.ParagraphCountsResult{
		TargetType: target.TargetType,
		TargetID:   target.TargetID,
		Counts:     counts,
	}, nil
}
