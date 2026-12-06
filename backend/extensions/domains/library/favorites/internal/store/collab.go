package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

type subscriptionDoc struct {
	FavoriteID          int64  `bson:"favoriteId"`
	SubscriberAccountID string `bson:"subscriberAccountId"`
	SubscriberUID       int64  `bson:"subscriberUid"`
	CreatedAt           int64  `bson:"createdAt"`
}

type collaboratorDoc struct {
	FavoriteID            int64  `bson:"favoriteId"`
	CollaboratorAccountID string `bson:"collaboratorAccountId"`
	CollaboratorUID       int64  `bson:"collaboratorUid"`
	Role                  string `bson:"role"`
	AddedByAccountID      string `bson:"addedByAccountId"`
	CreatedAt             int64  `bson:"createdAt"`
	UpdatedAt             int64  `bson:"updatedAt"`
}

type collabLogDoc struct {
	LogID          string `bson:"logId"`
	FavoriteID     int64  `bson:"favoriteId"`
	ActorAccountID string `bson:"actorAccountId"`
	ActorUID       int64  `bson:"actorUid,omitempty"`
	Action         string `bson:"action"`
	TargetType     string `bson:"targetType,omitempty"`
	TargetRef      string `bson:"targetRef,omitempty"`
	TargetUID      int64  `bson:"targetUid,omitempty"`
	Detail         string `bson:"detail,omitempty"`
	CreatedAt      int64  `bson:"createdAt"`
}

func (s Store) resolveFolderRole(ctx context.Context, db *mongo.Database, folder folderDoc, accountID string) (string, error) {
	if accountID == "" {
		return "", nil
	}
	if folder.OwnerAccountID == accountID {
		return api.RoleOwner, nil
	}
	var doc collaboratorDoc
	err := db.Collection(collectionFavoriteCollabs).FindOne(ctx, bson.M{
		"favoriteId":            folder.FavoriteID,
		"collaboratorAccountId": accountID,
	}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return doc.Role, nil
}

func (s Store) canEditFolder(ctx context.Context, db *mongo.Database, folder folderDoc, accountID string) (bool, error) {
	role, err := s.resolveFolderRole(ctx, db, folder, accountID)
	if err != nil {
		return false, err
	}
	return role == api.RoleOwner || role == api.RoleEditor, nil
}

func (s Store) canViewFolder(ctx context.Context, db *mongo.Database, folder folderDoc, viewerAccountID string) (string, error) {
	role, err := s.resolveFolderRole(ctx, db, folder, viewerAccountID)
	if err != nil {
		return "", err
	}
	if role != "" {
		return role, nil
	}
	vis := folder.Visibility
	if vis == "" {
		vis = api.VisibilityPublic
	}
	if vis != api.VisibilityPublic {
		return "", api.ErrForbidden
	}
	if err := s.checkViewerAccess(ctx, folder.OwnerAccountID, folder.OwnerUID, viewerAccountID); err != nil {
		return "", err
	}
	return "", nil
}

func (s Store) appendCollabLog(ctx context.Context, db *mongo.Database, entry collabLogDoc) error {
	_, err := db.Collection(collectionFavoriteCollabLogs).InsertOne(ctx, entry)
	return err
}

func (s Store) GetFolderDetail(ctx context.Context, viewerAccountID string, favoriteID int64) (api.FolderDetail, error) {
	db, err := s.database()
	if err != nil {
		return api.FolderDetail{}, err
	}
	var folder folderDoc
	err = db.Collection(collectionFavorites, options.Collection().SetReadPreference(readpref.SecondaryPreferred())).
		FindOne(ctx, bson.M{"favoritesId": favoriteID}).Decode(&folder)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.FolderDetail{}, api.ErrNotFound
	}
	if err != nil {
		return api.FolderDetail{}, err
	}
	role, err := s.canViewFolder(ctx, db, folder, viewerAccountID)
	if err != nil {
		return api.FolderDetail{}, err
	}

	preview, total, err := s.queryItems(ctx, db, api.ListItemsQuery{
		ViewerAccountID: viewerAccountID,
		FavoriteID:      favoriteID,
		Sort:            api.SortCustom,
		Page:            1,
		PageSize:        folderPreviewLimit,
	})
	if err != nil {
		return api.FolderDetail{}, err
	}

	subscribed := false
	if viewerAccountID != "" {
		cnt, sErr := db.Collection(collectionFavoriteSubs, options.Collection().SetReadPreference(readpref.SecondaryPreferred())).
			CountDocuments(ctx, bson.M{"favoriteId": favoriteID, "subscriberAccountId": viewerAccountID})
		if sErr != nil {
			return api.FolderDetail{}, sErr
		}
		subscribed = cnt > 0
	}

	return api.FolderDetail{
		Folder:       toAPIFolder(folder),
		ItemCount:    total,
		ViewerRole:   role,
		Subscribed:   subscribed,
		ItemsPreview: preview,
	}, nil
}

func (s Store) Subscribe(ctx context.Context, subscriberAccountID string, subscriberUID, favoriteID, now int64) (api.Folder, bool, error) {
	db, err := s.database()
	if err != nil {
		return api.Folder{}, false, err
	}
	var (
		out     folderDoc
		created bool
	)
	err = s.withTx(ctx, func(tx context.Context) error {
		foldersCol := db.Collection(collectionFavorites, options.Collection().SetReadPreference(readpref.Primary()))
		if err := foldersCol.FindOne(tx, bson.M{"favoritesId": favoriteID}).Decode(&out); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		if out.OwnerAccountID == subscriberAccountID {
			return api.ErrSelfOperation
		}
		if _, err := s.canViewFolder(tx, db, out, subscriberAccountID); err != nil {
			return err
		}
		res, err := db.Collection(collectionFavoriteSubs).UpdateOne(
			tx,
			bson.M{"favoriteId": favoriteID, "subscriberAccountId": subscriberAccountID},
			bson.M{
				"$setOnInsert": subscriptionDoc{
					FavoriteID:          favoriteID,
					SubscriberAccountID: subscriberAccountID,
					SubscriberUID:       subscriberUID,
					CreatedAt:           now,
				},
			},
			options.UpdateOne().SetUpsert(true),
		)
		if err != nil && !mongo.IsDuplicateKeyError(err) {
			return err
		}
		if res != nil && res.UpsertedCount > 0 {
			created = true
			if err := foldersCol.FindOneAndUpdate(
				tx,
				bson.M{"favoritesId": favoriteID},
				bson.M{"$inc": bson.M{"subscriberCount": int64(1)}},
				options.FindOneAndUpdate().SetReturnDocument(options.After),
			).Decode(&out); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return api.Folder{}, false, err
	}
	return toAPIFolder(out), created, nil
}

func (s Store) Unsubscribe(ctx context.Context, subscriberAccountID string, favoriteID int64) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	return s.withTx(ctx, func(tx context.Context) error {
		res, err := db.Collection(collectionFavoriteSubs).DeleteOne(tx, bson.M{
			"favoriteId":          favoriteID,
			"subscriberAccountId": subscriberAccountID,
		})
		if err != nil {
			return err
		}
		if res != nil && res.DeletedCount > 0 {
			_, err = db.Collection(collectionFavorites).UpdateOne(
				tx,
				bson.M{"favoritesId": favoriteID, "subscriberCount": bson.M{"$gt": int64(0)}},
				bson.M{"$inc": bson.M{"subscriberCount": int64(-1)}},
			)
			return err
		}
		return nil
	})
}

func (s Store) ListSubscriptions(ctx context.Context, subscriberAccountID string, page, pageSize int) ([]api.FolderSubscription, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	subsCol := db.Collection(collectionFavoriteSubs, options.Collection().SetReadPreference(readpref.SecondaryPreferred()))
	filter := bson.M{"subscriberAccountId": subscriberAccountID}
	total, err := subsCol.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.FolderSubscription{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	cur, err := subsCol.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "favoriteId", Value: -1}}).
		SetSkip(skip).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		_ = cur.Close(ctx) // Subscription list cursor drained or errored; close error cannot alter decoded rows.
	}()
	var subDocs []subscriptionDoc
	if err := cur.All(ctx, &subDocs); err != nil {
		return nil, 0, err
	}
	if len(subDocs) == 0 {
		return []api.FolderSubscription{}, total, nil
	}
	ids := make([]int64, 0, len(subDocs))
	for _, sd := range subDocs {
		ids = append(ids, sd.FavoriteID)
	}
	fCur, err := db.Collection(collectionFavorites, options.Collection().SetReadPreference(readpref.SecondaryPreferred())).
		Find(ctx, bson.M{"favoritesId": bson.M{"$in": ids}})
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		_ = fCur.Close(ctx) // Subscribed folders cursor drained or errored; close error cannot alter decoded folders.
	}()
	var fDocs []folderDoc
	if err := fCur.All(ctx, &fDocs); err != nil {
		return nil, 0, err
	}
	byID := make(map[int64]folderDoc, len(fDocs))
	for _, fd := range fDocs {
		byID[fd.FavoriteID] = fd
	}
	out := make([]api.FolderSubscription, 0, len(subDocs))
	for _, sd := range subDocs {
		fd, ok := byID[sd.FavoriteID]
		if !ok {
			continue
		}
		if _, vErr := s.canViewFolder(ctx, db, fd, subscriberAccountID); vErr != nil {
			continue
		}
		out = append(out, api.FolderSubscription{
			Folder:       toAPIFolder(fd),
			SubscribedAt: sd.CreatedAt,
		})
	}
	return out, total, nil
}

func (s Store) ListCollaborators(ctx context.Context, viewerAccountID string, favoriteID int64) ([]api.Collaborator, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	var folder folderDoc
	err = db.Collection(collectionFavorites, options.Collection().SetReadPreference(readpref.SecondaryPreferred())).
		FindOne(ctx, bson.M{"favoritesId": favoriteID}).Decode(&folder)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, api.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	role, err := s.resolveFolderRole(ctx, db, folder, viewerAccountID)
	if err != nil {
		return nil, err
	}
	if role == "" {
		return nil, api.ErrForbidden
	}
	cur, err := db.Collection(collectionFavoriteCollabs, options.Collection().SetReadPreference(readpref.SecondaryPreferred())).
		Find(ctx, bson.M{"favoriteId": favoriteID}, options.Find().SetSort(bson.D{{Key: "createdAt", Value: 1}}))
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = cur.Close(ctx) // Collaborator list cursor drained or errored; close error cannot alter decoded rows.
	}()
	var docs []collaboratorDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]api.Collaborator, 0, len(docs))
	for _, d := range docs {
		out = append(out, api.Collaborator{
			FavoriteID:            d.FavoriteID,
			CollaboratorAccountID: d.CollaboratorAccountID,
			CollaboratorUID:       d.CollaboratorUID,
			Role:                  d.Role,
			AddedByAccountID:      d.AddedByAccountID,
			CreatedAt:             d.CreatedAt,
			UpdatedAt:             d.UpdatedAt,
		})
	}
	return out, nil
}

func (s Store) UpsertCollaborator(ctx context.Context, ownerAccountID string, ownerUID, favoriteID, targetUID int64, role string, now int64) (api.Collaborator, error) {
	if !api.ValidCollaboratorRole(role) {
		return api.Collaborator{}, api.ErrForbidden
	}
	if s.deps.Accounts == nil {
		return api.Collaborator{}, errors.New("account directory unavailable")
	}
	target, found, err := s.deps.Accounts.ByUID(ctx, targetUID)
	if err != nil {
		return api.Collaborator{}, err
	}
	if !found || target.AccountID == "" {
		return api.Collaborator{}, api.ErrTargetNotFound
	}
	if target.AccountID == ownerAccountID {
		return api.Collaborator{}, api.ErrSelfOperation
	}
	if s.deps.Blocking != nil {
		blocked, byOther, _, bErr := s.deps.Blocking.BlockRelations(ctx, ownerAccountID, target.AccountID, target.UID)
		if bErr != nil {
			return api.Collaborator{}, bErr
		}
		if blocked || byOther {
			return api.Collaborator{}, api.ErrPrivacyRestricted
		}
	}
	db, err := s.database()
	if err != nil {
		return api.Collaborator{}, err
	}
	var saved collaboratorDoc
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
		if folder.OwnerAccountID != ownerAccountID {
			return api.ErrForbidden
		}
		err = db.Collection(collectionFavoriteCollabs).FindOneAndUpdate(
			tx,
			bson.M{"favoriteId": favoriteID, "collaboratorAccountId": target.AccountID},
			bson.M{
				"$set": bson.M{
					"collaboratorUid":  target.UID,
					"role":             role,
					"addedByAccountId": ownerAccountID,
					"updatedAt":        now,
				},
				"$setOnInsert": bson.M{
					"favoriteId":            favoriteID,
					"collaboratorAccountId": target.AccountID,
					"createdAt":             now,
				},
			},
			options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
		).Decode(&saved)
		if err != nil {
			return err
		}
		return s.appendCollabLog(tx, db, collabLogDoc{
			LogID:          s.newLogID(now),
			FavoriteID:     favoriteID,
			ActorAccountID: ownerAccountID,
			ActorUID:       ownerUID,
			Action:         api.ActionAddCollaborator,
			TargetUID:      target.UID,
			Detail:         role,
			CreatedAt:      now,
		})
	})
	if err != nil {
		return api.Collaborator{}, err
	}
	return api.Collaborator{
		FavoriteID:            saved.FavoriteID,
		CollaboratorAccountID: saved.CollaboratorAccountID,
		CollaboratorUID:       saved.CollaboratorUID,
		Role:                  saved.Role,
		AddedByAccountID:      saved.AddedByAccountID,
		CreatedAt:             saved.CreatedAt,
		UpdatedAt:             saved.UpdatedAt,
	}, nil
}

func (s Store) RemoveCollaborator(ctx context.Context, actorAccountID string, actorUID, favoriteID, targetUID int64, now int64) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	var targetAccountID string
	if s.deps.Accounts != nil {
		if target, found, aErr := s.deps.Accounts.ByUID(ctx, targetUID); aErr == nil && found {
			targetAccountID = target.AccountID
		}
	}
	return s.withTx(ctx, func(tx context.Context) error {
		var folder folderDoc
		err := db.Collection(collectionFavorites, options.Collection().SetReadPreference(readpref.Primary())).
			FindOne(tx, bson.M{"favoritesId": favoriteID}).Decode(&folder)
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.ErrNotFound
		}
		if err != nil {
			return err
		}
		isOwner := folder.OwnerAccountID == actorAccountID
		isSelfLeave := (targetAccountID != "" && targetAccountID == actorAccountID) || (actorUID > 0 && actorUID == targetUID)
		if !isOwner && !isSelfLeave {
			return api.ErrForbidden
		}
		filter := bson.M{"favoriteId": favoriteID, "collaboratorUid": targetUID}
		if targetAccountID != "" {
			filter = bson.M{"favoriteId": favoriteID, "collaboratorAccountId": targetAccountID}
		}
		res, err := db.Collection(collectionFavoriteCollabs).DeleteOne(tx, filter)
		if err != nil {
			return err
		}
		if res != nil && res.DeletedCount > 0 {
			return s.appendCollabLog(tx, db, collabLogDoc{
				LogID:          s.newLogID(now),
				FavoriteID:     favoriteID,
				ActorAccountID: actorAccountID,
				ActorUID:       actorUID,
				Action:         api.ActionRemoveCollaborator,
				TargetUID:      targetUID,
				CreatedAt:      now,
			})
		}
		return nil
	})
}

func (s Store) ListActivityLogs(ctx context.Context, viewerAccountID string, favoriteID int64, page, pageSize int) ([]api.ActivityLog, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	var folder folderDoc
	err = db.Collection(collectionFavorites, options.Collection().SetReadPreference(readpref.SecondaryPreferred())).
		FindOne(ctx, bson.M{"favoritesId": favoriteID}).Decode(&folder)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, 0, api.ErrNotFound
	}
	if err != nil {
		return nil, 0, err
	}
	if _, err := s.canViewFolder(ctx, db, folder, viewerAccountID); err != nil {
		return nil, 0, err
	}
	col := db.Collection(collectionFavoriteCollabLogs, options.Collection().SetReadPreference(readpref.SecondaryPreferred()))
	filter := bson.M{"favoriteId": favoriteID}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.ActivityLog{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "logId", Value: -1}}).
		SetSkip(skip).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		_ = cur.Close(ctx) // Activity log cursor drained or errored; close error cannot alter decoded entries.
	}()
	var docs []collabLogDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.ActivityLog, 0, len(docs))
	for _, d := range docs {
		out = append(out, api.ActivityLog{
			LogID:          d.LogID,
			FavoriteID:     d.FavoriteID,
			ActorAccountID: d.ActorAccountID,
			ActorUID:       d.ActorUID,
			Action:         d.Action,
			TargetType:     d.TargetType,
			TargetRef:      d.TargetRef,
			TargetUID:      d.TargetUID,
			Detail:         d.Detail,
			CreatedAt:      d.CreatedAt,
		})
	}
	return out, total, nil
}
