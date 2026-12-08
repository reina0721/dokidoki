package store

import (
	"context"
	"errors"
	"slices"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
)

const maxHierarchyWalkNodes = 1024

type wikiRevisionDoc struct {
	TagID           int64             `store:"tagId"`
	RevisionNumber  int64             `store:"revisionNumber"`
	EditorAccountID string            `store:"editorAccountId"`
	WikiSummary     map[string]string `store:"wikiSummary,omitempty"`
	WikiDescription map[string]string `store:"wikiDescription,omitempty"`
	CoverKey        string            `store:"coverKey,omitempty"`
	EditComment     string            `store:"editComment,omitempty"`
	CreatedAt       int64             `store:"createdAt"`
}

func toAPIWikiRevision(d wikiRevisionDoc) api.WikiRevision {
	return api.WikiRevision{
		TagID:           d.TagID,
		RevisionNumber:  d.RevisionNumber,
		EditorAccountID: d.EditorAccountID,
		WikiSummary:     cloneStringMap(d.WikiSummary),
		WikiDescription: cloneStringMap(d.WikiDescription),
		CoverKey:        d.CoverKey,
		EditComment:     d.EditComment,
		CreatedAt:       d.CreatedAt,
	}
}

func (s *Tags) UpdateWiki(ctx context.Context, in api.UpdateWikiInput) (api.Tag, api.WikiRevision, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.Tag{}, api.WikiRevision{}, err
	}
	var updated tagDoc
	var rev wikiRevisionDoc
	err = st.WithinTx(ctx, func(tx context.Context) error {
		var curDoc tagDoc
		err := st.Collection(collectionTags).FindOne(tx, datastore.Eq("tagId", in.TagID), datastore.FindOneOptions{}, &curDoc)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrNotFound
		}
		if err != nil {
			return err
		}
		if curDoc.MergedIntoTagID > 0 {
			return api.ErrMerged
		}

		mut := datastore.NewMutation().Set("updatedAt", in.Now)
		nextSummary := cloneStringMap(curDoc.WikiSummary)
		if in.WikiSummarySet {
			nextSummary = cloneStringMap(in.WikiSummary)
			if len(nextSummary) == 0 {
				mut = mut.Unset("wikiSummary")
			} else {
				mut = mut.Set("wikiSummary", nextSummary)
			}
		}
		nextDesc := cloneStringMap(curDoc.WikiDescription)
		if in.WikiDescriptionSet {
			nextDesc = cloneStringMap(in.WikiDescription)
			if len(nextDesc) == 0 {
				mut = mut.Unset("wikiDescription")
			} else {
				mut = mut.Set("wikiDescription", nextDesc)
			}
		}
		nextCover := curDoc.CoverKey
		if in.CoverKey != nil {
			nextCover = *in.CoverKey
			if nextCover == "" {
				mut = mut.Unset("coverKey")
			} else {
				mut = mut.Set("coverKey", nextCover)
			}
		}

		if err := st.Collection(collectionTags).FindOneAndUpdate(
			tx,
			datastore.Eq("tagId", in.TagID),
			mut,
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		); err != nil {
			return err
		}

		var lastRev struct {
			RevisionNumber int64 `store:"revisionNumber"`
		}
		err = st.Collection(collectionWikiRevisions).FindOne(
			tx,
			datastore.Eq("tagId", in.TagID),
			datastore.FindOneOptions{
				Sort:       []datastore.SortField{datastore.Desc("revisionNumber")},
				Projection: []string{"revisionNumber"},
			},
			&lastRev,
		)
		if err != nil && !errors.Is(err, datastore.ErrNotFound) {
			return err
		}

		rev = wikiRevisionDoc{
			TagID:           in.TagID,
			RevisionNumber:  lastRev.RevisionNumber + 1,
			EditorAccountID: in.EditorAccountID,
			WikiSummary:     nextSummary,
			WikiDescription: nextDesc,
			CoverKey:        nextCover,
			EditComment:     in.EditComment,
			CreatedAt:       in.Now,
		}
		return st.Collection(collectionWikiRevisions).InsertOne(tx, rev)
	})
	if err != nil {
		return api.Tag{}, api.WikiRevision{}, err
	}
	return toAPITag(updated, nil), toAPIWikiRevision(rev), nil
}

func (s *Tags) ListWikiRevisions(ctx context.Context, tagID int64, page, pageSize int) ([]api.WikiRevision, int64, error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}
	col := st.Collection(collectionWikiRevisions)
	filter := datastore.Eq("tagId", tagID)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.WikiRevision{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	var docs []wikiRevisionDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("revisionNumber")},
		Skip:  skip,
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.WikiRevision, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIWikiRevision(d))
	}
	return out, total, nil
}

func (s *Tags) GetHierarchyAndSynonyms(ctx context.Context, tagID int64, acceptedLocales []string) (parents []api.Tag, children []api.Tag, synonyms []api.Tag, err error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, nil, nil, err
	}
	col := st.Collection(collectionTags)
	var self tagDoc
	err = col.FindOne(ctx, datastore.Eq("tagId", tagID), datastore.FindOneOptions{}, &self)
	if errors.Is(err, datastore.ErrNotFound) {
		return nil, nil, nil, api.ErrNotFound
	}
	if err != nil {
		return nil, nil, nil, err
	}

	parents = []api.Tag{}
	if len(self.ParentTagIDs) > 0 {
		var docs []tagDoc
		if err := col.Find(
			ctx,
			datastore.In("tagId", self.ParentTagIDs),
			datastore.FindOptions{Sort: []datastore.SortField{datastore.Asc("tagId")}},
			&docs,
		); err != nil {
			return nil, nil, nil, err
		}
		parents = make([]api.Tag, 0, len(docs))
		for _, d := range docs {
			parents = append(parents, toAPITag(d, acceptedLocales))
		}
	}

	var childDocs []tagDoc
	if err := col.Find(
		ctx,
		datastore.And(
			datastore.Eq("parentTagIds", tagID),
			datastore.Or(
				datastore.Exists("mergedIntoTagId", false),
				datastore.Eq("mergedIntoTagId", int64(0)),
			),
		),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Asc("tagId")}},
		&childDocs,
	); err != nil {
		return nil, nil, nil, err
	}
	children = make([]api.Tag, 0, len(childDocs))
	for _, d := range childDocs {
		children = append(children, toAPITag(d, acceptedLocales))
	}

	var synDocs []tagDoc
	if err := col.Find(
		ctx,
		datastore.Eq("mergedIntoTagId", tagID),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Asc("tagId")}},
		&synDocs,
	); err != nil {
		return nil, nil, nil, err
	}
	synonyms = make([]api.Tag, 0, len(synDocs))
	for _, d := range synDocs {
		synonyms = append(synonyms, toAPITag(d, acceptedLocales))
	}

	return parents, children, synonyms, nil
}

func (s *Tags) AddParent(ctx context.Context, tagID, parentTagID int64, maxDepth, maxParents int, now int64) (api.Tag, error) {
	if tagID <= 0 || parentTagID <= 0 {
		return api.Tag{}, api.ErrInvalidTarget
	}
	if tagID == parentTagID {
		return api.Tag{}, api.ErrCycle
	}
	if maxDepth <= 0 {
		maxDepth = 5
	}
	if maxParents <= 0 {
		maxParents = 5
	}
	st, err := s.requireStore()
	if err != nil {
		return api.Tag{}, err
	}

	var updated tagDoc
	err = st.WithinTx(ctx, func(tx context.Context) error {
		col := st.Collection(collectionTags)
		docs, err := s.fetchDocsByIDs(tx, st, []int64{tagID, parentTagID}, nil)
		if err != nil {
			return err
		}
		child, okChild := docs[tagID]
		parent, okParent := docs[parentTagID]
		if !okChild || !okParent {
			return api.ErrNotFound
		}
		if child.MergedIntoTagID > 0 || parent.MergedIntoTagID > 0 {
			return api.ErrMerged
		}
		if slices.Contains(child.ParentTagIDs, parentTagID) {
			updated = child
			return nil
		}
		if len(child.ParentTagIDs) >= maxParents {
			return api.ErrParentLimitReached
		}

		// Ancestor walk upward from parentTagID to detect cycles and compute max ancestor depth.
		ancestorDepth := 0
		visitedAnc := map[int64]bool{parentTagID: true}
		frontier := slices.Clone(parent.ParentTagIDs)
		for len(frontier) > 0 {
			ancestorDepth++
			next := make([]int64, 0)
			toFetch := make([]int64, 0, len(frontier))
			for _, aid := range frontier {
				if aid == tagID {
					return api.ErrCycle
				}
				if aid <= 0 || visitedAnc[aid] {
					continue
				}
				if len(visitedAnc) >= maxHierarchyWalkNodes {
					return api.ErrDepthExceeded
				}
				visitedAnc[aid] = true
				toFetch = append(toFetch, aid)
			}
			if len(toFetch) == 0 {
				break
			}
			batch, err := s.fetchDocsByIDs(tx, st, toFetch, []string{"tagId", "parentTagIds"})
			if err != nil {
				return err
			}
			for _, aid := range toFetch {
				if adoc, ok := batch[aid]; ok {
					for _, pid := range adoc.ParentTagIDs {
						if pid == tagID {
							return api.ErrCycle
						}
						if pid > 0 && !visitedAnc[pid] {
							next = append(next, pid)
						}
					}
				}
			}
			frontier = next
			if ancestorDepth > maxDepth {
				return api.ErrDepthExceeded
			}
		}

		// Descendant walk downward from tagID to compute subtree height and double-check cycles.
		descendantDepth := 0
		visitedDesc := map[int64]bool{tagID: true}
		downFrontier := []int64{tagID}
		for len(downFrontier) > 0 {
			var rows []struct {
				TagID int64 `store:"tagId"`
			}
			if err := col.Find(
				tx,
				datastore.In("parentTagIds", downFrontier),
				datastore.FindOptions{Projection: []string{"tagId"}},
				&rows,
			); err != nil {
				return err
			}
			nextDown := make([]int64, 0, len(rows))
			for _, r := range rows {
				if r.TagID == parentTagID {
					return api.ErrCycle
				}
				if r.TagID <= 0 || visitedDesc[r.TagID] {
					continue
				}
				if len(visitedDesc) >= maxHierarchyWalkNodes {
					return api.ErrDepthExceeded
				}
				visitedDesc[r.TagID] = true
				nextDown = append(nextDown, r.TagID)
			}
			if len(nextDown) == 0 {
				break
			}
			descendantDepth++
			if ancestorDepth+1+descendantDepth > maxDepth {
				return api.ErrDepthExceeded
			}
			downFrontier = nextDown
		}

		if ancestorDepth+1+descendantDepth > maxDepth {
			return api.ErrDepthExceeded
		}

		return col.FindOneAndUpdate(
			tx,
			datastore.Eq("tagId", tagID),
			datastore.NewMutation().
				AddToSet("parentTagIds", parentTagID).
				Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		)
	})
	if err != nil {
		return api.Tag{}, err
	}
	return toAPITag(updated, nil), nil
}

func (s *Tags) RemoveParent(ctx context.Context, tagID, parentTagID int64, now int64) (api.Tag, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.Tag{}, err
	}
	var updated tagDoc
	err = st.Collection(collectionTags).FindOneAndUpdate(
		ctx,
		datastore.Eq("tagId", tagID),
		datastore.NewMutation().
			Pull("parentTagIds", parentTagID).
			Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Tag{}, api.ErrNotFound
	}
	if err != nil {
		return api.Tag{}, err
	}
	return toAPITag(updated, nil), nil
}

func (s *Tags) MergeTag(ctx context.Context, sourceTagID, targetTagID int64, now int64) (api.MergeResult, error) {
	if sourceTagID <= 0 || targetTagID <= 0 {
		return api.MergeResult{}, api.ErrInvalidTarget
	}
	if sourceTagID == targetTagID {
		return api.MergeResult{}, api.ErrCycle
	}
	st, err := s.requireStore()
	if err != nil {
		return api.MergeResult{}, err
	}

	var result api.MergeResult
	err = st.WithinTx(ctx, func(tx context.Context) error {
		canonMap, docs, err := s.resolveMergeChains(tx, st, []int64{sourceTagID, targetTagID}, true)
		if err != nil {
			return err
		}
		srcDoc, okSrc := docs[sourceTagID]
		_, okTgt := docs[targetTagID]
		if !okSrc || !okTgt {
			return api.ErrNotFound
		}
		canonicalTargetID := canonMap[targetTagID]
		if canonicalTargetID <= 0 {
			canonicalTargetID = targetTagID
		}
		if canonicalTargetID == sourceTagID {
			return api.ErrCycle
		}
		if _, exists := docs[canonicalTargetID]; !exists {
			return api.ErrNotFound
		}
		if srcDoc.MergedIntoTagID == canonicalTargetID {
			result = api.MergeResult{
				SourceTagID:    sourceTagID,
				CanonicalTagID: canonicalTargetID,
			}
			return nil
		}

		tagsCol := st.Collection(collectionTags)
		subsCol := st.Collection(collectionSubscriptions)

		// 1. Mark source as merged into canonical target and detach its hierarchy parents.
		if _, err := tagsCol.UpdateOne(
			tx,
			datastore.Eq("tagId", sourceTagID),
			datastore.NewMutation().
				Set("mergedIntoTagId", canonicalTargetID).
				Set("subscriberCount", int64(0)).
				Set("updatedAt", now).
				Unset("parentTagIds"),
			false,
		); err != nil {
			return err
		}

		// 2. Detach source from any children that referenced it as a parent.
		if _, err := tagsCol.UpdateMany(
			tx,
			datastore.Eq("parentTagIds", sourceTagID),
			datastore.NewMutation().
				Pull("parentTagIds", sourceTagID).
				Set("updatedAt", now),
		); err != nil {
			return err
		}

		// 3. Flatten any existing aliases pointing to source onto canonicalTargetID.
		repointRes, err := tagsCol.UpdateMany(
			tx,
			datastore.Eq("mergedIntoTagId", sourceTagID),
			datastore.NewMutation().
				Set("mergedIntoTagId", canonicalTargetID).
				Set("updatedAt", now),
		)
		if err != nil {
			return err
		}

		// 4. Migrate subscriptions from sourceTagID onto canonicalTargetID transaction-safely.
		var srcSubs []subscriptionDoc
		if err := subsCol.Find(tx, datastore.Eq("tagId", sourceTagID), datastore.FindOptions{}, &srcSubs); err != nil {
			return err
		}

		var moved int64
		for _, sub := range srcSubs {
			upRes, err := subsCol.UpdateOne(
				tx,
				datastore.And(
					datastore.Eq("accountId", sub.AccountID),
					datastore.Eq("tagId", canonicalTargetID),
				),
				datastore.NewMutation().
					SetOnInsert("accountId", sub.AccountID).
					SetOnInsert("tagId", canonicalTargetID).
					SetOnInsert("createdAt", sub.CreatedAt),
				true,
			)
			if err != nil {
				return err
			}
			if upRes.Upserted > 0 {
				moved++
			}
		}
		if len(srcSubs) > 0 {
			if _, err := subsCol.DeleteMany(tx, datastore.Eq("tagId", sourceTagID)); err != nil {
				return err
			}
		}

		// 5. Recompute exact subscriberCount on canonicalTargetID inside the transaction.
		totalSubs, err := subsCol.Count(tx, datastore.Eq("tagId", canonicalTargetID))
		if err != nil {
			return err
		}
		if _, err := tagsCol.UpdateOne(
			tx,
			datastore.Eq("tagId", canonicalTargetID),
			datastore.NewMutation().
				Set("subscriberCount", totalSubs).
				Set("updatedAt", now),
			false,
		); err != nil {
			return err
		}

		result = api.MergeResult{
			SourceTagID:         sourceTagID,
			CanonicalTagID:      canonicalTargetID,
			RepointedAliasCount: repointRes.Modified,
			MovedSubscribers:    moved,
		}
		return nil
	})
	if err != nil {
		return api.MergeResult{}, err
	}
	return result, nil
}

func (s *Tags) UnmergeTag(ctx context.Context, tagID int64, now int64) (api.Tag, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.Tag{}, err
	}
	var updated tagDoc
	err = st.Collection(collectionTags).FindOneAndUpdate(
		ctx,
		datastore.Eq("tagId", tagID),
		datastore.NewMutation().
			Unset("mergedIntoTagId").
			Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Tag{}, api.ErrNotFound
	}
	if err != nil {
		return api.Tag{}, err
	}
	return toAPITag(updated, nil), nil
}

func (s *Tags) LockTag(ctx context.Context, in api.LockInput) (api.Tag, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.Tag{}, err
	}
	var updated tagDoc
	err = st.Collection(collectionTags).FindOneAndUpdate(
		ctx,
		datastore.Eq("tagId", in.TagID),
		datastore.NewMutation().
			Set("locked", true).
			Set("autoLockExempt", false).
			Set("lockReason", in.Reason).
			Set("lockedByAccountId", in.ActorAccountID).
			Set("lockedAt", in.Now).
			Set("updatedAt", in.Now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Tag{}, api.ErrNotFound
	}
	if err != nil {
		return api.Tag{}, err
	}
	return toAPITag(updated, nil), nil
}

func (s *Tags) UnlockTag(ctx context.Context, tagID int64, now int64) (api.Tag, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.Tag{}, err
	}
	var updated tagDoc
	err = st.Collection(collectionTags).FindOneAndUpdate(
		ctx,
		datastore.Eq("tagId", tagID),
		datastore.NewMutation().
			Set("locked", false).
			Set("autoLockExempt", true).
			Set("updatedAt", now).
			Unset("lockReason", "lockedByAccountId", "lockedAt"),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Tag{}, api.ErrNotFound
	}
	if err != nil {
		return api.Tag{}, err
	}
	return toAPITag(updated, nil), nil
}

func (s *Tags) SetFeaturedWorks(ctx context.Context, tagID int64, works []api.TagFeaturedWork, maxFeatured int, now int64) (api.Tag, error) {
	if maxFeatured > 0 && len(works) > maxFeatured {
		return api.Tag{}, api.ErrFeaturedLimit
	}
	st, err := s.requireStore()
	if err != nil {
		return api.Tag{}, err
	}
	var updated tagDoc
	err = st.WithinTx(ctx, func(tx context.Context) error {
		var curDoc tagDoc
		err := st.Collection(collectionTags).FindOne(tx, datastore.Eq("tagId", tagID), datastore.FindOneOptions{}, &curDoc)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrNotFound
		}
		if err != nil {
			return err
		}
		if curDoc.MergedIntoTagID > 0 {
			return api.ErrMerged
		}
		docs := make([]featuredWorkDoc, 0, len(works))
		for _, w := range works {
			addedAt := w.AddedAt
			if addedAt <= 0 {
				addedAt = now
			}
			docs = append(docs, featuredWorkDoc{
				Kind:    w.Kind,
				ID:      w.ID,
				Order:   w.Order,
				AddedBy: w.AddedBy,
				AddedAt: addedAt,
			})
		}
		mut := datastore.NewMutation().Set("updatedAt", now)
		if len(docs) == 0 {
			mut = mut.Unset("featuredWorks")
		} else {
			mut = mut.Set("featuredWorks", docs)
		}
		return st.Collection(collectionTags).FindOneAndUpdate(
			tx,
			datastore.Eq("tagId", tagID),
			mut,
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		)
	})
	if err != nil {
		return api.Tag{}, err
	}
	return toAPITag(updated, nil), nil
}

func (s *Tags) RemoveFeaturedWork(ctx context.Context, tagID int64, kind, workID string, now int64) (api.Tag, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.Tag{}, err
	}
	var updated tagDoc
	err = st.Collection(collectionTags).FindOneAndUpdate(
		ctx,
		datastore.Eq("tagId", tagID),
		datastore.NewMutation().
			PullFilter("featuredWorks", datastore.And(
				datastore.Eq("kind", kind),
				datastore.Eq("id", workID),
			)).
			Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Tag{}, api.ErrNotFound
	}
	if err != nil {
		return api.Tag{}, err
	}
	return toAPITag(updated, nil), nil
}
