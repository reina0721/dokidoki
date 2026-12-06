package store

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

func legacyAwareVideoFilter() bson.M {
	return bson.M{
		"$or": bson.A{
			bson.M{"targetType": api.TargetVideo},
			bson.M{"targetType": bson.M{"$exists": false}},
			bson.M{"targetType": ""},
		},
	}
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
	db, err := s.database()
	if err != nil {
		return api.FavoriteItem{}, err
	}
	var folder folderDoc
	err = db.Collection(collectionFavorites).FindOne(ctx, bson.M{"favoritesId": in.FavoriteID}).Decode(&folder)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.FavoriteItem{}, api.ErrNotFound
	}
	if err != nil {
		return api.FavoriteItem{}, err
	}
	canEdit, err := s.canEditFolder(ctx, db, folder, in.ActorAccountID)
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
	itemsCol := db.Collection(collectionFavoriteItems)

	// Check if already present so updates remain idempotent even at cap.
	var existing favoriteItemDoc
	findErr := itemsCol.FindOne(ctx, bson.M{"favoriteId": in.FavoriteID, "videoUuid": slotKey}).Decode(&existing)
	alreadyExists := findErr == nil
	if findErr != nil && !errors.Is(findErr, mongo.ErrNoDocuments) {
		return api.FavoriteItem{}, findErr
	}
	if !alreadyExists {
		maxItems := s.maxItemsPerFolder(ctx)
		currentCount, cErr := itemsCol.CountDocuments(ctx, bson.M{"favoriteId": in.FavoriteID})
		if cErr != nil {
			return api.FavoriteItem{}, cErr
		}
		if int(currentCount) >= maxItems {
			return api.FavoriteItem{}, api.ErrFolderFull
		}
	}

	setFields := bson.M{
		"targetType": in.TargetType,
		"targetRef":  canonicalRef,
		"updatedAt":  in.Now,
	}
	if videoID > 0 {
		setFields["videoId"] = videoID
	}
	if title != "" {
		setFields["title"] = title
	}
	if cover != "" {
		setFields["cover"] = cover
	}
	if duration > 0 {
		setFields["duration"] = duration
	}
	if authorAccountID != "" {
		setFields["authorAccountId"] = authorAccountID
	}
	if authorUID > 0 {
		setFields["authorUid"] = authorUID
	}
	if in.Note != nil {
		setFields["note"] = *in.Note
	}
	if in.SortWeight != nil {
		setFields["sortWeight"] = *in.SortWeight
	}

	var saved favoriteItemDoc
	err = itemsCol.FindOneAndUpdate(
		ctx,
		bson.M{"favoriteId": in.FavoriteID, "videoUuid": slotKey},
		bson.M{
			"$set": setFields,
			"$setOnInsert": bson.M{
				"favoriteId":       in.FavoriteID,
				"videoUuid":        slotKey,
				"addedByAccountId": in.ActorAccountID,
				"addedAt":          in.Now,
			},
		},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&saved)
	if mongo.IsDuplicateKeyError(err) {
		err = itemsCol.FindOneAndUpdate(
			ctx,
			bson.M{"favoriteId": in.FavoriteID, "videoUuid": slotKey},
			bson.M{"$set": setFields},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&saved)
	}
	if err != nil {
		return api.FavoriteItem{}, err
	}

	_, _ = db.Collection(collectionFavorites).UpdateOne(
		ctx,
		bson.M{"favoritesId": in.FavoriteID},
		bson.M{"$set": bson.M{"updatedAt": in.Now}},
	)
	if !alreadyExists {
		_ = s.appendCollabLog(ctx, db, collabLogDoc{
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
	db, err := s.database()
	if err != nil {
		return err
	}
	var folder folderDoc
	err = db.Collection(collectionFavorites).FindOne(ctx, bson.M{"favoritesId": favoriteID}).Decode(&folder)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.ErrNotFound
	}
	if err != nil {
		return err
	}
	canEdit, err := s.canEditFolder(ctx, db, folder, actorAccountID)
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
	res, err := db.Collection(collectionFavoriteItems).DeleteOne(ctx, bson.M{"favoriteId": favoriteID, "videoUuid": slotKey})
	if err != nil {
		return err
	}
	_, _ = db.Collection(collectionFavorites).UpdateOne(
		ctx,
		bson.M{"favoritesId": favoriteID},
		bson.M{"$set": bson.M{"updatedAt": now}},
	)
	if res != nil && res.DeletedCount > 0 {
		_ = s.appendCollabLog(ctx, db, collabLogDoc{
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

func (s Store) queryItems(ctx context.Context, db *mongo.Database, q api.ListItemsQuery) ([]api.FavoriteItem, int64, error) {
	itemsCol := db.Collection(collectionFavoriteItems, options.Collection().SetReadPreference(readpref.SecondaryPreferred()))
	var andClauses bson.A
	andClauses = append(andClauses, bson.M{"favoriteId": q.FavoriteID})
	if q.TargetType != "" {
		if q.TargetType == api.TargetVideo {
			andClauses = append(andClauses, legacyAwareVideoFilter())
		} else {
			andClauses = append(andClauses, bson.M{"targetType": q.TargetType})
		}
	}
	if term := strings.TrimSpace(q.Query); term != "" {
		re := bson.Regex{Pattern: regexp.QuoteMeta(term), Options: "i"}
		andClauses = append(andClauses, bson.M{
			"$or": bson.A{
				bson.M{"title": re},
				bson.M{"note": re},
			},
		})
	}
	filter := bson.M{"$and": andClauses}
	total, err := itemsCol.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.FavoriteItem{}, 0, nil
	}

	sortSpec := bson.D{{Key: "addedAt", Value: -1}, {Key: "videoUuid", Value: -1}}
	switch q.Sort {
	case api.SortCustom:
		sortSpec = bson.D{{Key: "sortWeight", Value: 1}, {Key: "addedAt", Value: -1}, {Key: "videoUuid", Value: 1}}
	case api.SortAddedAsc:
		sortSpec = bson.D{{Key: "addedAt", Value: 1}, {Key: "videoUuid", Value: 1}}
	}
	skip := int64((q.Page - 1) * q.PageSize)
	cur, err := itemsCol.Find(ctx, filter, options.Find().
		SetSort(sortSpec).
		SetSkip(skip).
		SetLimit(int64(q.PageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		_ = cur.Close(ctx) // Item list cursor drained or errored; close error cannot alter decoded items.
	}()
	var docs []favoriteItemDoc
	if err := cur.All(ctx, &docs); err != nil {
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
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	var folder folderDoc
	err = db.Collection(collectionFavorites, options.Collection().SetReadPreference(readpref.SecondaryPreferred())).
		FindOne(ctx, bson.M{"favoritesId": q.FavoriteID}).Decode(&folder)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, 0, api.ErrNotFound
	}
	if err != nil {
		return nil, 0, err
	}
	if _, err := s.canViewFolder(ctx, db, folder, q.ViewerAccountID); err != nil {
		return nil, 0, err
	}
	return s.queryItems(ctx, db, q)
}

func (s Store) ReorderItems(ctx context.Context, actorAccountID string, actorUID, favoriteID int64, items []api.ReorderItemInput, now int64) (int, error) {
	if len(items) == 0 {
		return 0, nil
	}
	db, err := s.database()
	if err != nil {
		return 0, err
	}
	var updated int
	err = s.withTx(ctx, func(tx context.Context) error {
		var folder folderDoc
		err := db.Collection(collectionFavorites, options.Collection().SetReadPreference(readpref.Primary())).
			FindOne(tx, bson.M{"favoritesId": favoriteID}).Decode(&folder)
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.ErrNotFound
		}
		if err != nil {
			return err
		}
		canEdit, err := s.canEditFolder(tx, db, folder, actorAccountID)
		if err != nil {
			return err
		}
		if !canEdit {
			return api.ErrForbidden
		}
		itemsCol := db.Collection(collectionFavoriteItems)
		count := 0
		for _, item := range items {
			slotKey := itemSlotKey(item.TargetType, item.TargetRef)
			res, uErr := itemsCol.UpdateOne(
				tx,
				bson.M{"favoriteId": favoriteID, "videoUuid": slotKey},
				bson.M{"$set": bson.M{
					"targetType": item.TargetType,
					"targetRef":  item.TargetRef,
					"sortWeight": item.SortWeight,
					"updatedAt":  now,
				}},
			)
			if uErr != nil {
				return uErr
			}
			if res != nil && res.MatchedCount > 0 {
				count++
			}
		}
		if _, err := db.Collection(collectionFavorites).UpdateOne(
			tx,
			bson.M{"favoritesId": favoriteID},
			bson.M{"$set": bson.M{"updatedAt": now}},
		); err != nil {
			return err
		}
		if err := s.appendCollabLog(tx, db, collabLogDoc{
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
	db, err := s.database()
	if err != nil {
		return api.BatchTransferSummary{}, err
	}
	maxItems := s.maxItemsPerFolder(ctx)
	var summary api.BatchTransferSummary
	err = s.withTx(ctx, func(tx context.Context) error {
		foldersCol := db.Collection(collectionFavorites, options.Collection().SetReadPreference(readpref.Primary()))
		var srcFolder, dstFolder folderDoc
		if err := foldersCol.FindOne(tx, bson.M{"favoritesId": in.SourceFavoriteID}).Decode(&srcFolder); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		if err := foldersCol.FindOne(tx, bson.M{"favoritesId": in.TargetFavoriteID}).Decode(&dstFolder); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		srcEdit, err := s.canEditFolder(tx, db, srcFolder, in.ActorAccountID)
		if err != nil {
			return err
		}
		dstEdit, err := s.canEditFolder(tx, db, dstFolder, in.ActorAccountID)
		if err != nil {
			return err
		}
		if !srcEdit || !dstEdit {
			return api.ErrForbidden
		}

		itemsCol := db.Collection(collectionFavoriteItems)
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

		srcCur, err := itemsCol.Find(tx, bson.M{
			"favoriteId": in.SourceFavoriteID,
			"videoUuid":  bson.M{"$in": slotKeys},
		})
		if err != nil {
			return err
		}
		var srcDocs []favoriteItemDoc
		decodeErr := srcCur.All(tx, &srcDocs)
		_ = srcCur.Close(tx) // Source transfer cursor drained; close error cannot alter decoded documents.
		if decodeErr != nil {
			return decodeErr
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
		existingDstCur, err := itemsCol.Find(tx, bson.M{
			"favoriteId": in.TargetFavoriteID,
			"videoUuid":  bson.M{"$in": slotKeys},
		}, options.Find().SetProjection(bson.M{"videoUuid": 1}))
		if err != nil {
			return err
		}
		var existingDst []struct {
			VideoUUID string `bson:"videoUuid"`
		}
		dstDecErr := existingDstCur.All(tx, &existingDst)
		_ = existingDstCur.Close(tx) // Target overlap cursor drained; close error cannot alter overlap set.
		if dstDecErr != nil {
			return dstDecErr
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
			dstCount, cErr := itemsCol.CountDocuments(tx, bson.M{"favoriteId": in.TargetFavoriteID})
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
				bson.M{"favoriteId": in.TargetFavoriteID, "videoUuid": doc.VideoUUID},
				bson.M{
					"$set": bson.M{
						"targetType":       doc.TargetType,
						"targetRef":        doc.TargetRef,
						"videoId":          doc.VideoID,
						"title":            doc.Title,
						"cover":            doc.Cover,
						"duration":         doc.Duration,
						"authorAccountId":  doc.AuthorAccountID,
						"authorUid":        doc.AuthorUID,
						"note":             doc.Note,
						"sortWeight":       doc.SortWeight,
						"addedByAccountId": in.ActorAccountID,
						"updatedAt":        in.Now,
					},
					"$setOnInsert": bson.M{
						"favoriteId": in.TargetFavoriteID,
						"videoUuid":  doc.VideoUUID,
						"addedAt":    in.Now,
					},
				},
				options.UpdateOne().SetUpsert(true),
			)
			if uErr != nil {
				return uErr
			}
		}

		if in.Mode == api.TransferModeMove {
			if _, err := itemsCol.DeleteMany(tx, bson.M{
				"favoriteId": in.SourceFavoriteID,
				"videoUuid":  bson.M{"$in": transferredKeys},
			}); err != nil {
				return err
			}
			if _, err := foldersCol.UpdateOne(tx, bson.M{"favoritesId": in.SourceFavoriteID}, bson.M{"$set": bson.M{"updatedAt": in.Now}}); err != nil {
				return err
			}
		}
		if _, err := foldersCol.UpdateOne(tx, bson.M{"favoritesId": in.TargetFavoriteID}, bson.M{"$set": bson.M{"updatedAt": in.Now}}); err != nil {
			return err
		}

		if err := s.appendCollabLog(tx, db, collabLogDoc{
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
		if err := s.appendCollabLog(tx, db, collabLogDoc{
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
