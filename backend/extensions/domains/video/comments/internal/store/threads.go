package store

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
)

const (
	maxThreadAncestorDepth = 64
	maxThreadDescendants   = 50
	maxThreadScanReplies   = 500
)

func (s *CommentStore) ListReplies(ctx context.Context, q api.ReplyListQuery) ([]api.Comment, *api.ReplyCursor, bool, error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, nil, false, err
	}
	col := st.Collection("video-comments")
	var root commentDoc
	if err := col.FindOne(ctx, datastore.Eq("commentId", q.RootCommentID), datastore.FindOneOptions{}, &root); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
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

	clauses := []datastore.Filter{
		datastore.Eq("rootCommentId", q.RootCommentID),
		publicModerationFilter(q.ViewerAccountID),
	}
	blockedAuthors, textMatch := s.viewerBlockingRules(ctx, q.ViewerAccountID)
	if len(blockedAuthors) > 0 {
		clauses = append(clauses, datastore.Nin("accountId", blockedAuthors))
	}
	if q.AfterCommentID != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Gt("createdAt", q.AfterCreatedAt),
			datastore.And(datastore.Eq("createdAt", q.AfterCreatedAt), datastore.Gt("commentId", q.AfterCommentID)),
		))
	}

	var docs []commentDoc
	if err := col.Find(ctx, datastore.And(clauses...), datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Asc("createdAt"), datastore.Asc("commentId")},
		Limit: int64(limit + 1),
	}, &docs); err != nil {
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
	s.hydrateComments(ctx, st, out, q.ViewerAccountID)

	var nextCursor *api.ReplyCursor
	if hasMore && len(docs) > 0 {
		last := docs[len(docs)-1]
		nextCursor = &api.ReplyCursor{CreatedAt: last.CreatedAt, CommentID: last.CommentID}
	}
	return out, nextCursor, hasMore, nil
}

func (s *CommentStore) GetThread(ctx context.Context, commentID, viewerAccountID, unlockToken string) (api.ThreadResult, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.ThreadResult{}, err
	}
	col := st.Collection("video-comments")
	var focus commentDoc
	if err := col.FindOne(ctx, datastore.Eq("commentId", commentID), datastore.FindOneOptions{}, &focus); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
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
	// and descendant walks execute in memory with only 2 queries total.
	var rootDoc commentDoc
	hasRoot := false
	if focus.RootCommentID == "" {
		rootDoc = focus
		hasRoot = true
	} else {
		if err := col.FindOne(ctx, datastore.Eq("commentId", rootID), datastore.FindOneOptions{}, &rootDoc); err == nil {
			hasRoot = true
		} else if !errors.Is(err, datastore.ErrNotFound) {
			return api.ThreadResult{}, err
		}
	}

	blockedAuthors, textMatch := s.viewerBlockingRules(ctx, viewerAccountID)
	replyClauses := []datastore.Filter{
		datastore.Eq("rootCommentId", rootID),
		publicModerationFilter(viewerAccountID),
	}
	if len(blockedAuthors) > 0 {
		replyClauses = append(replyClauses, datastore.Nin("accountId", blockedAuthors))
	}
	var allReplies []commentDoc
	if err := col.Find(ctx, datastore.And(replyClauses...), datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Asc("createdAt"), datastore.Asc("commentId")},
		Limit: maxThreadScanReplies,
	}, &allReplies); err != nil {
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
	s.hydrateComments(ctx, st, out, viewerAccountID)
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
	st, err := s.requireStore()
	if err != nil {
		return api.Comment{}, err
	}
	col := st.Collection("video-comments")
	var cur commentDoc
	if err := col.FindOne(ctx, datastore.Eq("commentId", commentID), datastore.FindOneOptions{}, &cur); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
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
		unpinFilter := datastore.And(
			targetMatchFilter(tt, tid),
			datastore.Eq("pinned", true),
			datastore.Ne("commentId", commentID),
		)
		if _, uErr := col.UpdateMany(tx, unpinFilter, datastore.NewMutation().Set("pinned", false).Set("updatedAt", now)); uErr != nil {
			return uErr
		}
		fErr := col.FindOneAndUpdate(
			tx,
			datastore.And(datastore.Eq("commentId", commentID), datastore.Ne("tombstoned", true)),
			datastore.NewMutation().Set("pinned", true).Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		)
		if errors.Is(fErr, datastore.ErrNotFound) {
			return api.ErrNotFound
		}
		return fErr
	})
	if err != nil {
		return api.Comment{}, err
	}
	out := []api.Comment{toAPIComment(updated)}
	s.hydrateComments(ctx, st, out, actorAccountID)
	return out[0], nil
}

func (s *CommentStore) Unpin(ctx context.Context, commentID, actorAccountID string, isAdmin bool, now int64) error {
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	col := st.Collection("video-comments")
	var cur commentDoc
	if err := col.FindOne(ctx, datastore.Eq("commentId", commentID), datastore.FindOneOptions{}, &cur); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrNotFound
		}
		return err
	}
	if err := s.requireOwnerOrAdmin(ctx, cur, actorAccountID, isAdmin); err != nil {
		return err
	}
	_, err = col.UpdateOne(ctx, datastore.Eq("commentId", commentID), datastore.NewMutation().Set("pinned", false).Set("updatedAt", now), false)
	return err
}

func (s *CommentStore) Feature(ctx context.Context, commentID, actorAccountID string, isAdmin bool, now int64) (api.Comment, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.Comment{}, err
	}
	col := st.Collection("video-comments")
	var cur commentDoc
	if err := col.FindOne(ctx, datastore.Eq("commentId", commentID), datastore.FindOneOptions{}, &cur); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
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
		datastore.And(datastore.Eq("commentId", commentID), datastore.Ne("tombstoned", true)),
		datastore.NewMutation().Set("featured", true).Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.Comment{}, api.ErrNotFound
		}
		return api.Comment{}, err
	}
	out := []api.Comment{toAPIComment(updated)}
	s.hydrateComments(ctx, st, out, actorAccountID)
	return out[0], nil
}

func (s *CommentStore) Unfeature(ctx context.Context, commentID, actorAccountID string, isAdmin bool, now int64) error {
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	col := st.Collection("video-comments")
	var cur commentDoc
	if err := col.FindOne(ctx, datastore.Eq("commentId", commentID), datastore.FindOneOptions{}, &cur); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrNotFound
		}
		return err
	}
	if err := s.requireOwnerOrAdmin(ctx, cur, actorAccountID, isAdmin); err != nil {
		return err
	}
	_, err = col.UpdateOne(ctx, datastore.Eq("commentId", commentID), datastore.NewMutation().Set("featured", false).Set("updatedAt", now), false)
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
	st, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}
	filter := datastore.And(
		targetMatchFilter(target.TargetType, target.TargetID),
		datastore.Eq("moderationStatus", api.ModerationPending),
	)
	col := st.Collection("video-comments")
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Comment{}, 0, nil
	}
	skip := int64((q.Page - 1) * q.PageSize)
	var docs []commentDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("commentId")},
		Skip:  skip,
		Limit: int64(q.PageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Comment, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIComment(d))
	}
	s.hydrateComments(ctx, st, out, q.ActorAccountID)
	return out, total, nil
}

func (s *CommentStore) Approve(ctx context.Context, commentID, actorAccountID string, isAdmin bool, now int64) (api.Comment, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.Comment{}, err
	}
	col := st.Collection("video-comments")
	var cur commentDoc
	if err := col.FindOne(ctx, datastore.Eq("commentId", commentID), datastore.FindOneOptions{}, &cur); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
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
			datastore.And(
				datastore.Eq("commentId", commentID),
				datastore.Eq("moderationStatus", api.ModerationPending),
				datastore.Ne("tombstoned", true),
			),
			datastore.NewMutation().Set("moderationStatus", api.ModerationApproved).Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		)
		if errors.Is(fErr, datastore.ErrNotFound) {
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
	s.notifyTargetCommitted(st.DetachTx(ctx), updated, 1, now)
	out := []api.Comment{toAPIComment(updated)}
	s.hydrateComments(ctx, st, out, actorAccountID)
	return out[0], nil
}

func (s *CommentStore) Reject(ctx context.Context, commentID, actorAccountID string, isAdmin bool, now int64) error {
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	col := st.Collection("video-comments")
	var cur commentDoc
	if err := col.FindOne(ctx, datastore.Eq("commentId", commentID), datastore.FindOneOptions{}, &cur); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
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
			datastore.And(
				datastore.Eq("commentId", commentID),
				datastore.Eq("moderationStatus", api.ModerationPending),
				datastore.Ne("tombstoned", true),
			),
			datastore.NewMutation().Set("moderationStatus", api.ModerationRejected).Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&latest,
		)
		if errors.Is(fErr, datastore.ErrNotFound) {
			return api.ErrNotPending
		}
		if fErr != nil {
			return fErr
		}
		if err := st.Collection("removed-video-comments").InsertOne(tx, latest); err != nil && !errors.Is(err, datastore.ErrDuplicateKey) {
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
	st, err := s.requireStore()
	if err != nil {
		return api.ParagraphCountsResult{}, err
	}
	matchFilter := datastore.And(
		targetMatchFilter(target.TargetType, target.TargetID),
		datastore.Exists("paragraphHash", true),
		datastore.Gt("paragraphHash", ""),
		datastore.Or(
			datastore.Exists("moderationStatus", false),
			datastore.InAny("moderationStatus", api.ModerationApproved, "", nil),
		),
		datastore.Ne("tombstoned", true),
	)
	var rows []struct {
		Hash  string `store:"_id"`
		Count int64  `store:"count"`
	}
	if err := st.Collection("video-comments").AggregateGroup(ctx, datastore.GroupQuery{
		Match:   matchFilter,
		GroupBy: []string{"paragraphHash"},
		Metrics: []datastore.GroupMetric{{As: "count", Func: datastore.AggCount}},
	}, &rows); err != nil {
		return api.ParagraphCountsResult{}, err
	}
	counts := make(map[string]int64, len(rows))
	for _, row := range rows {
		if row.Hash != "" && row.Count > 0 {
			counts[row.Hash] = row.Count
		}
	}
	return api.ParagraphCountsResult{
		TargetType: target.TargetType,
		TargetID:   target.TargetID,
		Counts:     counts,
	}, nil
}

func (s *CommentStore) BlockCounts(ctx context.Context, targetType, targetRef, viewerAccountID, unlockToken string) (api.ParagraphCountsResult, error) {
	tt := strings.ToLower(strings.TrimSpace(targetType))
	if tt == "" {
		tt = api.DefaultTargetType
	}
	target, err := s.resolveTarget(ctx, tt, targetRef, viewerAccountID, unlockToken)
	if err != nil {
		return api.ParagraphCountsResult{}, err
	}
	st, err := s.requireStore()
	if err != nil {
		return api.ParagraphCountsResult{}, err
	}
	approvedNonTombstoned := datastore.And(
		targetMatchFilter(target.TargetType, target.TargetID),
		datastore.Or(
			datastore.Exists("moderationStatus", false),
			datastore.InAny("moderationStatus", api.ModerationApproved, "", nil),
		),
		datastore.Ne("tombstoned", true),
	)
	var blockRows []struct {
		BlockID string `store:"_id"`
		Count   int64  `store:"count"`
	}
	if err := st.Collection("video-comments").AggregateGroup(ctx, datastore.GroupQuery{
		Match: datastore.And(
			approvedNonTombstoned,
			datastore.Exists("blockId", true),
			datastore.Gt("blockId", ""),
		),
		GroupBy: []string{"blockId"},
		Metrics: []datastore.GroupMetric{{As: "count", Func: datastore.AggCount}},
	}, &blockRows); err != nil {
		return api.ParagraphCountsResult{}, err
	}
	counts := make(map[string]int64, len(blockRows))
	for _, row := range blockRows {
		if row.BlockID != "" && row.Count > 0 {
			counts[row.BlockID] = row.Count
		}
	}
	// Also include legacy paragraphHash-only annotations that lack a blockId.
	var legacyRows []struct {
		Hash  string `store:"_id"`
		Count int64  `store:"count"`
	}
	if err := st.Collection("video-comments").AggregateGroup(ctx, datastore.GroupQuery{
		Match: datastore.And(
			approvedNonTombstoned,
			datastore.Or(datastore.Exists("blockId", false), datastore.InAny("blockId", "", nil)),
			datastore.Exists("paragraphHash", true),
			datastore.Gt("paragraphHash", ""),
		),
		GroupBy: []string{"paragraphHash"},
		Metrics: []datastore.GroupMetric{{As: "count", Func: datastore.AggCount}},
	}, &legacyRows); err == nil {
		for _, row := range legacyRows {
			if row.Hash != "" && row.Count > 0 {
				counts[row.Hash] += row.Count
			}
		}
	}
	return api.ParagraphCountsResult{
		TargetType: target.TargetType,
		TargetID:   target.TargetID,
		Counts:     counts,
	}, nil
}
