package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/api"
)

func legacyAwareVideoFilter() datastore.Filter {
	return datastore.Or(
		datastore.Eq("targetType", api.TargetVideo),
		datastore.Exists("targetType", false),
		datastore.Eq("targetType", ""),
	)
}

func (s Store) resolveTargetMetadata(ctx context.Context, actorAccountID, targetType, targetRef string, titleHint *string) (canonicalRef string, videoID int64, title, summary, cover string, duration float64, authorAccountID string, authorUID int64, err error) {
	canonicalRef = targetRef
	if titleHint != nil {
		title = *titleHint
	}
	if targetType == api.TargetVideo {
		if s.deps.Videos != nil {
			v, found, rErr := s.deps.Videos.Resolve(ctx, targetRef)
			if rErr != nil {
				return "", 0, "", "", "", 0, "", 0, rErr
			}
			if !found || !v.Published {
				return "", 0, "", "", "", 0, "", 0, api.ErrVideoNotFound
			}
			canonicalRef = v.VideoUUID
			videoID = v.VideoID
			authorAccountID = v.AuthorAccountID
			authorUID = v.AuthorUID
		}
		if s.deps.Cards != nil && canonicalRef != "" {
			if cards, cErr := s.deps.Cards.BatchByRefs(ctx, []string{canonicalRef}); cErr == nil {
				if c, ok := cards[canonicalRef]; ok {
					if c.VideoID > 0 {
						videoID = c.VideoID
					}
					if c.Title != "" {
						title = c.Title
					}
					cover = c.Cover
					duration = c.Duration
					if c.AuthorAccountID != "" {
						authorAccountID = c.AuthorAccountID
					}
					if c.AuthorUID > 0 {
						authorUID = c.AuthorUID
					}
				}
			}
		}
		return canonicalRef, videoID, title, summary, cover, duration, authorAccountID, authorUID, nil
	}

	if s.deps.Works != nil {
		work, found, wErr := s.deps.Works.ResolveWork(ctx, actorAccountID, targetType, targetRef)
		if wErr == nil && found {
			if work.ID != "" {
				canonicalRef = work.ID
			}
			if work.Title != "" {
				title = work.Title
			}
			summary = work.Summary
			cover = work.CoverURL
			authorAccountID = work.AuthorAccountID
			authorUID = work.AuthorUID
		}
	}
	return canonicalRef, videoID, title, summary, cover, duration, authorAccountID, authorUID, nil
}

func (s Store) hydrateItems(ctx context.Context, viewerAccountID string, items []api.FavoriteItem) {
	if len(items) == 0 {
		return
	}
	var videoRefs []string
	for _, it := range items {
		if it.TargetType == api.TargetVideo && it.TargetRef != "" {
			videoRefs = append(videoRefs, it.TargetRef)
		}
	}
	if s.deps.Cards != nil && len(videoRefs) > 0 {
		if cards, cErr := s.deps.Cards.BatchByRefs(ctx, videoRefs); cErr == nil {
			for i := range items {
				if items[i].TargetType != api.TargetVideo {
					continue
				}
				if c, ok := cards[items[i].TargetRef]; ok {
					if c.VideoID > 0 {
						items[i].VideoID = c.VideoID
					}
					if c.Title != "" {
						items[i].Title = c.Title
					}
					if c.Cover != "" {
						items[i].Cover = c.Cover
					}
					if c.Duration > 0 {
						items[i].Duration = c.Duration
					}
					if c.AuthorAccountID != "" {
						items[i].AuthorAccountID = c.AuthorAccountID
					}
					if c.AuthorUID > 0 {
						items[i].AuthorUID = c.AuthorUID
					}
					items[i].Available = true
				}
			}
		}
	}
	if s.deps.Works != nil {
		for i := range items {
			if items[i].TargetType == api.TargetVideo || items[i].TargetRef == "" {
				continue
			}
			work, found, err := s.deps.Works.ResolveWork(ctx, viewerAccountID, items[i].TargetType, items[i].TargetRef)
			if err == nil && found {
				if work.Title != "" {
					items[i].Title = work.Title
				}
				if work.Summary != "" {
					items[i].Summary = work.Summary
				}
				if work.CoverURL != "" {
					items[i].Cover = work.CoverURL
				}
				if work.AuthorAccountID != "" {
					items[i].AuthorAccountID = work.AuthorAccountID
				}
				if work.AuthorUID > 0 {
					items[i].AuthorUID = work.AuthorUID
				}
				items[i].Available = true
			}
		}
	}
}

func (s Store) AddItem(ctx context.Context, in api.UpsertItemInput) (api.FavoriteItem, error) {
	if !api.ValidTargetType(in.TargetType) || strings.TrimSpace(in.TargetRef) == "" {
		return api.FavoriteItem{}, api.ErrItemNotFound
	}
	ds, err := s.ds()
	if err != nil {
		return api.FavoriteItem{}, err
	}
	var folder folderDoc
	err = ds.Collection(collectionFavorites).FindOne(ctx, datastore.Eq("favoritesId", in.FavoriteID), datastore.FindOneOptions{}, &folder)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.FavoriteItem{}, api.ErrNotFound
	}
	if err != nil {
		return api.FavoriteItem{}, err
	}
	canEdit, err := s.canEditFolder(ctx, ds, folder, in.ActorAccountID)
	if err != nil {
		return api.FavoriteItem{}, err
	}
	if !canEdit {
		return api.FavoriteItem{}, api.ErrForbidden
	}

	canonicalRef, videoID, title, summary, cover, duration, authorAccountID, authorUID, err := s.resolveTargetMetadata(
		ctx, in.ActorAccountID, in.TargetType, in.TargetRef, in.Title,
	)
	if err != nil {
		return api.FavoriteItem{}, err
	}
	slotKey := itemSlotKey(in.TargetType, canonicalRef)
	itemsCol := ds.Collection(collectionFavoriteItems)

	// Check if already present so updates remain idempotent even at cap.
	var existing favoriteItemDoc
	findErr := itemsCol.FindOne(ctx, datastore.And(datastore.Eq("favoriteId", in.FavoriteID), datastore.Eq("videoUuid", slotKey)), datastore.FindOneOptions{}, &existing)
	alreadyExists := findErr == nil
	if findErr != nil && !errors.Is(findErr, datastore.ErrNotFound) {
		return api.FavoriteItem{}, findErr
	}
	if !alreadyExists {
		maxItems := s.maxItemsPerFolder(ctx)
		currentCount, cErr := itemsCol.Count(ctx, datastore.Eq("favoriteId", in.FavoriteID))
		if cErr != nil {
			return api.FavoriteItem{}, cErr
		}
		if int(currentCount) >= maxItems {
			return api.FavoriteItem{}, api.ErrFolderFull
		}
	}

	setMut := datastore.NewMutation().
		Set("targetType", in.TargetType).
		Set("targetRef", canonicalRef).
		Set("updatedAt", in.Now)
	if videoID > 0 {
		setMut = setMut.Set("videoId", videoID)
	}
	if title != "" {
		setMut = setMut.Set("title", title)
	}
	if cover != "" {
		setMut = setMut.Set("cover", cover)
	}
	if duration > 0 {
		setMut = setMut.Set("duration", duration)
	}
	if authorAccountID != "" {
		setMut = setMut.Set("authorAccountId", authorAccountID)
	}
	if authorUID > 0 {
		setMut = setMut.Set("authorUid", authorUID)
	}
	if in.Note != nil {
		setMut = setMut.Set("note", *in.Note)
	}
	if in.SortWeight != nil {
		setMut = setMut.Set("sortWeight", *in.SortWeight)
	}
	upsertMut := setMut.
		SetOnInsert("favoriteId", in.FavoriteID).
		SetOnInsert("videoUuid", slotKey).
		SetOnInsert("addedByAccountId", in.ActorAccountID).
		SetOnInsert("addedAt", in.Now)

	match := datastore.And(datastore.Eq("favoriteId", in.FavoriteID), datastore.Eq("videoUuid", slotKey))
	var saved favoriteItemDoc
	err = itemsCol.FindOneAndUpdate(ctx, match, upsertMut, datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true}, &saved)
	if errors.Is(err, datastore.ErrDuplicateKey) {
		err = itemsCol.FindOneAndUpdate(ctx, match, setMut, datastore.FindOneAndUpdateOptions{ReturnAfter: true}, &saved)
	}
	if err != nil {
		return api.FavoriteItem{}, err
	}

	_, _ = ds.Collection(collectionFavorites).UpdateOne(
		ctx,
		datastore.Eq("favoritesId", in.FavoriteID),
		datastore.NewMutation().Set("updatedAt", in.Now),
		false,
	)
	if !alreadyExists {
		_ = s.appendCollabLog(ctx, ds, collabLogDoc{
			LogID:          s.newLogID(in.Now),
			FavoriteID:     in.FavoriteID,
			ActorAccountID: in.ActorAccountID,
			ActorUID:       in.ActorUID,
			Action:         api.ActionAddItem,
			TargetType:     in.TargetType,
			TargetRef:      canonicalRef,
			CreatedAt:      in.Now,
		})
	}

	out := toAPIFavoriteItem(saved)
	if summary != "" {
		out.Summary = summary
	}
	return out, nil
}

func (s Store) RemoveItem(ctx context.Context, actorAccountID string, actorUID, favoriteID int64, targetType, targetRef string, now int64) error {
	if !api.ValidTargetType(targetType) || strings.TrimSpace(targetRef) == "" {
		return api.ErrItemNotFound
	}
	ds, err := s.ds()
	if err != nil {
		return err
	}
	var folder folderDoc
	err = ds.Collection(collectionFavorites).FindOne(ctx, datastore.Eq("favoritesId", favoriteID), datastore.FindOneOptions{}, &folder)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.ErrNotFound
	}
	if err != nil {
		return err
	}
	canEdit, err := s.canEditFolder(ctx, ds, folder, actorAccountID)
	if err != nil {
		return err
	}
	if !canEdit {
		return api.ErrForbidden
	}

	canonicalRef := targetRef
	if targetType == api.TargetVideo && s.deps.Videos != nil {
		if v, found, rErr := s.deps.Videos.Resolve(ctx, targetRef); rErr == nil && found && v.VideoUUID != "" {
			canonicalRef = v.VideoUUID
		}
	}
	slotKey := itemSlotKey(targetType, canonicalRef)
	deleted, err := ds.Collection(collectionFavoriteItems).DeleteOne(ctx, datastore.And(
		datastore.Eq("favoriteId", favoriteID),
		datastore.Eq("videoUuid", slotKey),
	))
	if err != nil {
		return err
	}
	_, _ = ds.Collection(collectionFavorites).UpdateOne(
		ctx,
		datastore.Eq("favoritesId", favoriteID),
		datastore.NewMutation().Set("updatedAt", now),
		false,
	)
	if deleted > 0 {
		_ = s.appendCollabLog(ctx, ds, collabLogDoc{
			LogID:          s.newLogID(now),
			FavoriteID:     favoriteID,
			ActorAccountID: actorAccountID,
			ActorUID:       actorUID,
			Action:         api.ActionRemoveItem,
			TargetType:     targetType,
			TargetRef:      canonicalRef,
			CreatedAt:      now,
		})
	}
	return nil
}

func (s Store) queryItems(ctx context.Context, ds datastore.Store, q api.ListItemsQuery) ([]api.FavoriteItem, int64, error) {
	itemsCol := ds.Collection(collectionFavoriteItems)
	andClauses := []datastore.Filter{datastore.Eq("favoriteId", q.FavoriteID)}
	if q.TargetType != "" {
		if q.TargetType == api.TargetVideo {
			andClauses = append(andClauses, legacyAwareVideoFilter())
		} else {
			andClauses = append(andClauses, datastore.Eq("targetType", q.TargetType))
		}
	}
	if term := strings.TrimSpace(q.Query); term != "" {
		andClauses = append(andClauses, datastore.Or(
			datastore.Contains("title", term, true),
			datastore.Contains("note", term, true),
		))
	}
	filter := datastore.And(andClauses...)
	total, err := itemsCol.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.FavoriteItem{}, 0, nil
	}

	sortSpec := []datastore.SortField{datastore.Desc("addedAt"), datastore.Desc("videoUuid")}
	switch q.Sort {
	case api.SortCustom:
		sortSpec = []datastore.SortField{datastore.Asc("sortWeight"), datastore.Desc("addedAt"), datastore.Asc("videoUuid")}
	case api.SortAddedAsc:
		sortSpec = []datastore.SortField{datastore.Asc("addedAt"), datastore.Asc("videoUuid")}
	}
	skip := int64((q.Page - 1) * q.PageSize)
	var docs []favoriteItemDoc
	if err := itemsCol.Find(ctx, filter, datastore.FindOptions{
		Sort:  sortSpec,
		Skip:  skip,
		Limit: int64(q.PageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.FavoriteItem, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIFavoriteItem(d))
	}
	s.hydrateItems(ctx, q.ViewerAccountID, out)
	return out, total, nil
}

func (s Store) ListItems(ctx context.Context, q api.ListItemsQuery) ([]api.FavoriteItem, int64, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, 0, err
	}
	var folder folderDoc
	err = ds.Collection(collectionFavorites).FindOne(ctx, datastore.Eq("favoritesId", q.FavoriteID), datastore.FindOneOptions{}, &folder)
	if errors.Is(err, datastore.ErrNotFound) {
		return nil, 0, api.ErrNotFound
	}
	if err != nil {
		return nil, 0, err
	}
	if _, err := s.canViewFolder(ctx, ds, folder, q.ViewerAccountID); err != nil {
		return nil, 0, err
	}
	return s.queryItems(ctx, ds, q)
}

func (s Store) ReorderItems(ctx context.Context, actorAccountID string, actorUID, favoriteID int64, items []api.ReorderItemInput, now int64) (int, error) {
	if len(items) == 0 {
		return 0, nil
	}
	ds, err := s.ds()
	if err != nil {
		return 0, err
	}
	var updated int
	err = s.withTx(ctx, func(tx context.Context) error {
		var folder folderDoc
		err := ds.Collection(collectionFavorites).FindOne(tx, datastore.Eq("favoritesId", favoriteID), datastore.FindOneOptions{}, &folder)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrNotFound
		}
		if err != nil {
			return err
		}
		canEdit, err := s.canEditFolder(tx, ds, folder, actorAccountID)
		if err != nil {
			return err
		}
		if !canEdit {
			return api.ErrForbidden
		}
		itemsCol := ds.Collection(collectionFavoriteItems)
		count := 0
		for _, item := range items {
			slotKey := itemSlotKey(item.TargetType, item.TargetRef)
			res, uErr := itemsCol.UpdateOne(
				tx,
				datastore.And(datastore.Eq("favoriteId", favoriteID), datastore.Eq("videoUuid", slotKey)),
				datastore.NewMutation().
					Set("targetType", item.TargetType).
					Set("targetRef", item.TargetRef).
					Set("sortWeight", item.SortWeight).
					Set("updatedAt", now),
				false,
			)
			if uErr != nil {
				return uErr
			}
			if res.Matched > 0 {
				count++
			}
		}
		if _, err := ds.Collection(collectionFavorites).UpdateOne(
			tx,
			datastore.Eq("favoritesId", favoriteID),
			datastore.NewMutation().Set("updatedAt", now),
			false,
		); err != nil {
			return err
		}
		if err := s.appendCollabLog(tx, ds, collabLogDoc{
			LogID:          s.newLogID(now),
			FavoriteID:     favoriteID,
			ActorAccountID: actorAccountID,
			ActorUID:       actorUID,
			Action:         api.ActionReorder,
			Detail:         fmt.Sprintf("reordered %d items", count),
			CreatedAt:      now,
		}); err != nil {
			return err
		}
		updated = count
		return nil
	})
	return updated, err
}

func (s Store) BatchTransfer(ctx context.Context, in api.BatchTransferInput) (api.BatchTransferSummary, error) {
	if (in.Mode != api.TransferModeMove && in.Mode != api.TransferModeCopy) ||
		in.SourceFavoriteID <= 0 || in.TargetFavoriteID <= 0 ||
		in.SourceFavoriteID == in.TargetFavoriteID || len(in.Items) == 0 {
		return api.BatchTransferSummary{}, api.ErrInvalidTransfer
	}
	ds, err := s.ds()
	if err != nil {
		return api.BatchTransferSummary{}, err
	}
	maxItems := s.maxItemsPerFolder(ctx)
	var summary api.BatchTransferSummary
	err = s.withTx(ctx, func(tx context.Context) error {
		foldersCol := ds.Collection(collectionFavorites)
		var srcFolder, dstFolder folderDoc
		if err := foldersCol.FindOne(tx, datastore.Eq("favoritesId", in.SourceFavoriteID), datastore.FindOneOptions{}, &srcFolder); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if err := foldersCol.FindOne(tx, datastore.Eq("favoritesId", in.TargetFavoriteID), datastore.FindOneOptions{}, &dstFolder); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		srcEdit, err := s.canEditFolder(tx, ds, srcFolder, in.ActorAccountID)
		if err != nil {
			return err
		}
		dstEdit, err := s.canEditFolder(tx, ds, dstFolder, in.ActorAccountID)
		if err != nil {
			return err
		}
		if !srcEdit || !dstEdit {
			return api.ErrForbidden
		}

		itemsCol := ds.Collection(collectionFavoriteItems)
		slotKeys := make([]string, 0, len(in.Items))
		seen := make(map[string]bool, len(in.Items))
		for _, ref := range in.Items {
			key := itemSlotKey(ref.TargetType, ref.TargetRef)
			if seen[key] {
				continue
			}
			seen[key] = true
			slotKeys = append(slotKeys, key)
		}

		var srcDocs []favoriteItemDoc
		if err := itemsCol.Find(tx, datastore.And(
			datastore.Eq("favoriteId", in.SourceFavoriteID),
			datastore.In("videoUuid", slotKeys),
		), datastore.FindOptions{}, &srcDocs); err != nil {
			return err
		}
		if len(srcDocs) == 0 {
			summary = api.BatchTransferSummary{
				Mode:             in.Mode,
				SourceFavoriteID: in.SourceFavoriteID,
				TargetFavoriteID: in.TargetFavoriteID,
				TransferredCount: 0,
				SkippedCount:     len(slotKeys),
			}
			return nil
		}

		// Determine how many items are genuinely new in target folder for accurate cap enforcement.
		var existingDst []struct {
			VideoUUID string `store:"videoUuid"`
		}
		if err := itemsCol.Find(tx, datastore.And(
			datastore.Eq("favoriteId", in.TargetFavoriteID),
			datastore.In("videoUuid", slotKeys),
		), datastore.FindOptions{Projection: []string{"videoUuid"}}, &existingDst); err != nil {
			return err
		}
		inDst := make(map[string]bool, len(existingDst))
		for _, row := range existingDst {
			inDst[row.VideoUUID] = true
		}

		netNew := 0
		for _, doc := range srcDocs {
			if !inDst[doc.VideoUUID] {
				netNew++
			}
		}
		if netNew > 0 {
			dstCount, cErr := itemsCol.Count(tx, datastore.Eq("favoriteId", in.TargetFavoriteID))
			if cErr != nil {
				return cErr
			}
			if int(dstCount)+netNew > maxItems {
				return api.ErrFolderFull
			}
		}

		transferredKeys := make([]string, 0, len(srcDocs))
		for _, doc := range srcDocs {
			doc = normalizeItemDoc(doc)
			transferredKeys = append(transferredKeys, doc.VideoUUID)
			_, uErr := itemsCol.UpdateOne(
				tx,
				datastore.And(datastore.Eq("favoriteId", in.TargetFavoriteID), datastore.Eq("videoUuid", doc.VideoUUID)),
				datastore.NewMutation().
					Set("targetType", doc.TargetType).
					Set("targetRef", doc.TargetRef).
					Set("videoId", doc.VideoID).
					Set("title", doc.Title).
					Set("cover", doc.Cover).
					Set("duration", doc.Duration).
					Set("authorAccountId", doc.AuthorAccountID).
					Set("authorUid", doc.AuthorUID).
					Set("note", doc.Note).
					Set("sortWeight", doc.SortWeight).
					Set("addedByAccountId", in.ActorAccountID).
					Set("updatedAt", in.Now).
					SetOnInsert("favoriteId", in.TargetFavoriteID).
					SetOnInsert("videoUuid", doc.VideoUUID).
					SetOnInsert("addedAt", in.Now),
				true,
			)
			if uErr != nil {
				return uErr
			}
		}

		if in.Mode == api.TransferModeMove {
			if _, err := itemsCol.DeleteMany(tx, datastore.And(
				datastore.Eq("favoriteId", in.SourceFavoriteID),
				datastore.In("videoUuid", transferredKeys),
			)); err != nil {
				return err
			}
			if _, err := foldersCol.UpdateOne(tx, datastore.Eq("favoritesId", in.SourceFavoriteID), datastore.NewMutation().Set("updatedAt", in.Now), false); err != nil {
				return err
			}
		}
		if _, err := foldersCol.UpdateOne(tx, datastore.Eq("favoritesId", in.TargetFavoriteID), datastore.NewMutation().Set("updatedAt", in.Now), false); err != nil {
			return err
		}

		if err := s.appendCollabLog(tx, ds, collabLogDoc{
			LogID:          s.newLogID(in.Now),
			FavoriteID:     in.TargetFavoriteID,
			ActorAccountID: in.ActorAccountID,
			ActorUID:       in.ActorUID,
			Action:         api.ActionTransferIn,
			Detail:         fmt.Sprintf("%s %d items from folder %d", in.Mode, len(srcDocs), in.SourceFavoriteID),
			CreatedAt:      in.Now,
		}); err != nil {
			return err
		}
		if err := s.appendCollabLog(tx, ds, collabLogDoc{
			LogID:          s.newLogID(in.Now + 1),
			FavoriteID:     in.SourceFavoriteID,
			ActorAccountID: in.ActorAccountID,
			ActorUID:       in.ActorUID,
			Action:         api.ActionTransferOut,
			Detail:         fmt.Sprintf("%s %d items to folder %d", in.Mode, len(srcDocs), in.TargetFavoriteID),
			CreatedAt:      in.Now,
		}); err != nil {
			return err
		}

		summary = api.BatchTransferSummary{
			Mode:             in.Mode,
			SourceFavoriteID: in.SourceFavoriteID,
			TargetFavoriteID: in.TargetFavoriteID,
			TransferredCount: len(srcDocs),
			SkippedCount:     len(slotKeys) - len(srcDocs),
		}
		return nil
	})
	return summary, err
}
