package store

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/api"
)

func remixKey(kind, id string) string {
	return kind + ":" + id
}

func splitRemixKey(key string) (string, string, bool) {
	k, id, ok := strings.Cut(key, ":")
	if !ok || k == "" || id == "" {
		return "", "", false
	}
	return k, id, true
}

func (s *CocreateStore) CreateRemix(ctx context.Context, in api.CreateRemixInput) (api.RemixNode, error) {
	ds, err := s.store()
	if err != nil {
		return api.RemixNode{}, err
	}
	now := s.nowMillis(in.Now)
	childKey := remixKey(in.WorkKind, in.WorkID)
	parentKey := remixKey(in.ParentKind, in.ParentID)
	if childKey == parentKey {
		return api.RemixNode{}, api.ErrRemixCycle
	}

	var saved api.RemixNode
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		col := ds.Collection(colRemixNodes)

		var parentDoc remixNodeDoc
		pErr := col.FindOne(
			txCtx,
			datastore.And(datastore.Eq("workKind", in.ParentKind), datastore.Eq("workId", in.ParentID)),
			datastore.FindOneOptions{},
			&parentDoc,
		)
		if pErr != nil && !errors.Is(pErr, datastore.ErrNotFound) {
			return pErr
		}
		parentExists := pErr == nil

		var rootKind, rootID string
		var newAncestors []string
		var newDepth int
		if parentExists {
			// O(1) materialized-path cycle check: parent already descends from child.
			if slices.Contains(parentDoc.Ancestors, childKey) {
				return api.ErrRemixCycle
			}
			rootKind = parentDoc.RootKind
			rootID = parentDoc.RootID
			newAncestors = make([]string, len(parentDoc.Ancestors)+1)
			copy(newAncestors, parentDoc.Ancestors)
			newAncestors[len(parentDoc.Ancestors)] = parentKey
			newDepth = parentDoc.Depth + 1
		} else {
			rootKind = in.ParentKind
			rootID = in.ParentID
			newAncestors = []string{parentKey}
			newDepth = 1
		}

		if in.MaxRemixDepth > 0 && newDepth > in.MaxRemixDepth {
			return api.ErrRemixDepthExceeded
		}

		var existingChild remixNodeDoc
		cErr := col.FindOne(
			txCtx,
			datastore.And(datastore.Eq("workKind", in.WorkKind), datastore.Eq("workId", in.WorkID)),
			datastore.FindOneOptions{},
			&existingChild,
		)
		if cErr != nil && !errors.Is(cErr, datastore.ErrNotFound) {
			return cErr
		}
		if cErr == nil {
			if existingChild.ParentKind != "" {
				return api.ErrRemixAlreadyLinked
			}
			// Child currently exists as an unlinked root sentinel with existing descendants.
			var descendants []remixNodeDoc
			if dErr := col.Find(txCtx, datastore.Eq("ancestors", childKey), datastore.FindOptions{}, &descendants); dErr != nil {
				return dErr
			}
			for _, desc := range descendants {
				if in.MaxRemixDepth > 0 && desc.Depth+newDepth > in.MaxRemixDepth {
					return api.ErrRemixDepthExceeded
				}
			}
			for _, desc := range descendants {
				merged := make([]string, 0, len(newAncestors)+len(desc.Ancestors))
				merged = append(merged, newAncestors...)
				merged = append(merged, desc.Ancestors...)
				if _, uErr := col.UpdateOne(
					txCtx,
					datastore.And(datastore.Eq("workKind", desc.WorkKind), datastore.Eq("workId", desc.WorkID)),
					datastore.NewMutation().
						Set("rootKind", rootKind).
						Set("rootId", rootID).
						Set("ancestors", merged).
						Set("depth", len(merged)).
						Set("updatedAt", now),
					false,
				); uErr != nil {
					return uErr
				}
			}

			var updatedChild remixNodeDoc
			if uErr := col.FindOneAndUpdate(
				txCtx,
				datastore.And(
					datastore.Eq("workKind", in.WorkKind),
					datastore.Eq("workId", in.WorkID),
					datastore.Eq("parentKind", ""),
				),
				datastore.NewMutation().
					Set("rootKind", rootKind).
					Set("rootId", rootID).
					Set("parentKind", in.ParentKind).
					Set("parentId", in.ParentID).
					Set("ancestors", newAncestors).
					Set("depth", newDepth).
					Set("remixType", in.RemixType).
					Set("relayTopic", in.RelayTopic).
					Set("note", in.Note).
					Set("authorAccountId", in.AuthorAccountID).
					Set("authorUid", in.AuthorUID).
					Set("updatedAt", now),
				datastore.FindOneAndUpdateOptions{ReturnAfter: true},
				&updatedChild,
			); uErr != nil {
				if errors.Is(uErr, datastore.ErrNotFound) {
					return api.ErrRemixAlreadyLinked
				}
				return uErr
			}
			saved = fromRemixNodeDoc(updatedChild)
		} else {
			node := api.RemixNode{
				WorkKind:        in.WorkKind,
				WorkID:          in.WorkID,
				RootKind:        rootKind,
				RootID:          rootID,
				ParentKind:      in.ParentKind,
				ParentID:        in.ParentID,
				Ancestors:       newAncestors,
				Depth:           newDepth,
				RemixType:       in.RemixType,
				RelayTopic:      in.RelayTopic,
				Note:            in.Note,
				AuthorAccountID: in.AuthorAccountID,
				AuthorUID:       in.AuthorUID,
				ChildCount:      0,
				CreatedAt:       now,
				UpdatedAt:       now,
			}
			if insErr := col.InsertOne(txCtx, toRemixNodeDoc(node)); insErr != nil {
				if errors.Is(insErr, datastore.ErrDuplicateKey) {
					return api.ErrRemixAlreadyLinked
				}
				return insErr
			}
			saved = node
		}

		// Ensure parent node exists and atomically increment parent childCount.
		if parentExists {
			if _, uErr := col.UpdateOne(
				txCtx,
				datastore.And(datastore.Eq("workKind", in.ParentKind), datastore.Eq("workId", in.ParentID)),
				datastore.NewMutation().Inc("childCount", int64(1)).Set("updatedAt", now),
				false,
			); uErr != nil {
				return uErr
			}
		} else {
			if _, uErr := col.UpdateOne(
				txCtx,
				datastore.And(datastore.Eq("workKind", in.ParentKind), datastore.Eq("workId", in.ParentID)),
				datastore.NewMutation().
					SetOnInsert("workKind", in.ParentKind).
					SetOnInsert("workId", in.ParentID).
					SetOnInsert("rootKind", in.ParentKind).
					SetOnInsert("rootId", in.ParentID).
					SetOnInsert("parentKind", "").
					SetOnInsert("parentId", "").
					SetOnInsert("ancestors", []string{}).
					SetOnInsert("depth", 0).
					SetOnInsert("remixType", api.RemixTypeRoot).
					SetOnInsert("authorAccountId", "").
					SetOnInsert("authorUid", int64(0)).
					SetOnInsert("createdAt", now).
					Inc("childCount", int64(1)).
					Set("updatedAt", now),
				true,
			); uErr != nil {
				return uErr
			}
		}
		return nil
	})
	if err != nil {
		return api.RemixNode{}, err
	}
	return saved, nil
}

func (s *CocreateStore) DeleteRemix(ctx context.Context, workKind, workID, actorAccountID string, isAdmin bool, now int64) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	ts := s.nowMillis(now)
	targetKey := remixKey(workKind, workID)

	return ds.WithinTx(ctx, func(txCtx context.Context) error {
		col := ds.Collection(colRemixNodes)
		var cur remixNodeDoc
		if fErr := col.FindOne(
			txCtx,
			datastore.And(datastore.Eq("workKind", workKind), datastore.Eq("workId", workID)),
			datastore.FindOneOptions{},
			&cur,
		); fErr != nil {
			if errors.Is(fErr, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return fErr
		}
		if cur.ParentKind == "" {
			return api.ErrNotFound
		}
		if !isAdmin && cur.AuthorAccountID != actorAccountID {
			return api.ErrForbidden
		}

		// Decrement parent childCount atomically.
		if _, uErr := col.UpdateOne(
			txCtx,
			datastore.And(
				datastore.Eq("workKind", cur.ParentKind),
				datastore.Eq("workId", cur.ParentID),
				datastore.Gt("childCount", int64(0)),
			),
			datastore.NewMutation().Inc("childCount", int64(-1)).Set("updatedAt", ts),
			false,
		); uErr != nil {
			return uErr
		}

		if cur.ChildCount == 0 {
			_, delErr := col.DeleteOne(txCtx, datastore.And(datastore.Eq("workKind", workKind), datastore.Eq("workId", workID)))
			return delErr
		}

		// Detach node with existing children: promote it to root of its own subtree and trim descendants' ancestors.
		if _, uErr := col.UpdateOne(
			txCtx,
			datastore.And(datastore.Eq("workKind", workKind), datastore.Eq("workId", workID)),
			datastore.NewMutation().
				Set("rootKind", workKind).
				Set("rootId", workID).
				Set("parentKind", "").
				Set("parentId", "").
				Set("ancestors", []string{}).
				Set("depth", 0).
				Set("remixType", api.RemixTypeRoot).
				Set("relayTopic", "").
				Set("note", "").
				Set("updatedAt", ts),
			false,
		); uErr != nil {
			return uErr
		}

		var descendants []remixNodeDoc
		if fErr := col.Find(txCtx, datastore.Eq("ancestors", targetKey), datastore.FindOptions{}, &descendants); fErr != nil {
			return fErr
		}
		for _, desc := range descendants {
			idx := slices.Index(desc.Ancestors, targetKey)
			if idx < 0 {
				continue
			}
			trimmed := append([]string{}, desc.Ancestors[idx:]...)
			if _, uErr := col.UpdateOne(
				txCtx,
				datastore.And(datastore.Eq("workKind", desc.WorkKind), datastore.Eq("workId", desc.WorkID)),
				datastore.NewMutation().
					Set("rootKind", workKind).
					Set("rootId", workID).
					Set("ancestors", trimmed).
					Set("depth", len(trimmed)).
					Set("updatedAt", ts),
				false,
			); uErr != nil {
				return uErr
			}
		}
		return nil
	})
}

func (s *CocreateStore) GetRemixLineage(ctx context.Context, workKind, workID string, childLimit int) (api.RemixLineage, error) {
	ds, err := s.store()
	if err != nil {
		return api.RemixLineage{}, err
	}
	if childLimit < 1 {
		childLimit = 50
	}
	if childLimit > 100 {
		childLimit = 100
	}
	col := ds.Collection(colRemixNodes)
	var target remixNodeDoc
	err = col.FindOne(
		ctx,
		datastore.And(datastore.Eq("workKind", workKind), datastore.Eq("workId", workID)),
		datastore.FindOneOptions{},
		&target,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.RemixLineage{}, api.ErrNotFound
	}
	if err != nil {
		return api.RemixLineage{}, err
	}

	ancestors := make([]api.RemixNode, 0, len(target.Ancestors))
	if len(target.Ancestors) > 0 {
		orFilters := make([]datastore.Filter, 0, len(target.Ancestors))
		for _, ak := range target.Ancestors {
			k, id, ok := splitRemixKey(ak)
			if ok {
				orFilters = append(orFilters, datastore.And(datastore.Eq("workKind", k), datastore.Eq("workId", id)))
			}
		}
		byKey := make(map[string]api.RemixNode, len(orFilters))
		if len(orFilters) > 0 {
			var ancDocs []remixNodeDoc
			if fErr := col.Find(ctx, datastore.Or(orFilters...), datastore.FindOptions{}, &ancDocs); fErr != nil {
				return api.RemixLineage{}, fErr
			}
			for _, d := range ancDocs {
				byKey[remixKey(d.WorkKind, d.WorkID)] = fromRemixNodeDoc(d)
			}
		}
		for _, ak := range target.Ancestors {
			if node, ok := byKey[ak]; ok {
				ancestors = append(ancestors, node)
			} else if k, id, valid := splitRemixKey(ak); valid {
				ancestors = append(ancestors, api.RemixNode{
					WorkKind:  k,
					WorkID:    id,
					RootKind:  target.RootKind,
					RootID:    target.RootID,
					Ancestors: []string{},
					RemixType: api.RemixTypeRoot,
				})
			}
		}
	}

	var childDocs []remixNodeDoc
	if err := col.Find(
		ctx,
		datastore.And(datastore.Eq("parentKind", workKind), datastore.Eq("parentId", workID)),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Asc("workId")},
			Limit: int64(childLimit + 1),
		},
		&childDocs,
	); err != nil {
		return api.RemixLineage{}, err
	}

	hasMore := len(childDocs) > childLimit
	if hasMore {
		childDocs = childDocs[:childLimit]
	}
	children := make([]api.RemixNode, len(childDocs))
	for i, d := range childDocs {
		children[i] = fromRemixNodeDoc(d)
	}

	return api.RemixLineage{
		Ancestors: ancestors,
		Node:      fromRemixNodeDoc(target),
		Children:  children,
		HasMore:   hasMore,
	}, nil
}

func (s *CocreateStore) GetRemixTree(ctx context.Context, workKind, workID string, maxDepth, maxNodes int) (api.RemixTree, error) {
	ds, err := s.store()
	if err != nil {
		return api.RemixTree{}, err
	}
	if maxDepth < 1 {
		maxDepth = 4
	}
	if maxNodes < 1 {
		maxNodes = 100
	}
	if maxNodes > 500 {
		maxNodes = 500
	}

	col := ds.Collection(colRemixNodes)
	var rootDoc remixNodeDoc
	err = col.FindOne(
		ctx,
		datastore.And(datastore.Eq("workKind", workKind), datastore.Eq("workId", workID)),
		datastore.FindOneOptions{},
		&rootDoc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.RemixTree{}, api.ErrNotFound
	}
	if err != nil {
		return api.RemixTree{}, err
	}

	rootNode := fromRemixNodeDoc(rootDoc)
	visited := map[string]bool{remixKey(rootNode.WorkKind, rootNode.WorkID): true}
	collected := make([]api.RemixNode, 0, min(maxNodes, 32))
	frontier := []api.RemixNode{rootNode}
	truncated := false

	for level := 0; level < maxDepth && len(frontier) > 0; level++ {
		if len(collected) >= maxNodes {
			truncated = true
			break
		}
		orFilters := make([]datastore.Filter, 0, len(frontier))
		for _, parent := range frontier {
			orFilters = append(orFilters, datastore.And(
				datastore.Eq("parentKind", parent.WorkKind),
				datastore.Eq("parentId", parent.WorkID),
			))
		}
		remaining := maxNodes - len(collected)
		var batch []remixNodeDoc
		if fErr := col.Find(
			ctx,
			datastore.Or(orFilters...),
			datastore.FindOptions{
				Sort:  []datastore.SortField{datastore.Asc("depth"), datastore.Asc("createdAt"), datastore.Asc("workId")},
				Limit: int64(remaining + 1),
			},
			&batch,
		); fErr != nil {
			return api.RemixTree{}, fErr
		}

		if len(batch) > remaining {
			truncated = true
			batch = batch[:remaining]
		}
		nextFrontier := make([]api.RemixNode, 0, len(batch))
		for _, d := range batch {
			k := remixKey(d.WorkKind, d.WorkID)
			if visited[k] {
				continue
			}
			visited[k] = true
			n := fromRemixNodeDoc(d)
			collected = append(collected, n)
			nextFrontier = append(nextFrontier, n)
		}
		frontier = nextFrontier
	}

	// If we reached maxDepth and any leaf in the final frontier still has children, mark truncated.
	if !truncated && len(frontier) > 0 {
		for _, node := range frontier {
			if node.ChildCount > 0 {
				truncated = true
				break
			}
		}
	}

	return api.RemixTree{
		Root:      rootNode,
		Nodes:     collected,
		Truncated: truncated,
	}, nil
}
