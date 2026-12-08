package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/api"
)

type subscriptionDoc struct {
	FavoriteID          int64  `store:"favoriteId"`
	SubscriberAccountID string `store:"subscriberAccountId"`
	SubscriberUID       int64  `store:"subscriberUid"`
	CreatedAt           int64  `store:"createdAt"`
}

type collaboratorDoc struct {
	FavoriteID            int64  `store:"favoriteId"`
	CollaboratorAccountID string `store:"collaboratorAccountId"`
	CollaboratorUID       int64  `store:"collaboratorUid"`
	Role                  string `store:"role"`
	AddedByAccountID      string `store:"addedByAccountId"`
	CreatedAt             int64  `store:"createdAt"`
	UpdatedAt             int64  `store:"updatedAt"`
}

type collabLogDoc struct {
	LogID          string `store:"logId"`
	FavoriteID     int64  `store:"favoriteId"`
	ActorAccountID string `store:"actorAccountId"`
	ActorUID       int64  `store:"actorUid,omitempty"`
	Action         string `store:"action"`
	TargetType     string `store:"targetType,omitempty"`
	TargetRef      string `store:"targetRef,omitempty"`
	TargetUID      int64  `store:"targetUid,omitempty"`
	Detail         string `store:"detail,omitempty"`
	CreatedAt      int64  `store:"createdAt"`
}

func (s Store) resolveFolderRole(ctx context.Context, ds datastore.Store, folder folderDoc, accountID string) (string, error) {
	if accountID == "" {
		return "", nil
	}
	if folder.OwnerAccountID == accountID {
		return api.RoleOwner, nil
	}
	var doc collaboratorDoc
	err := ds.Collection(collectionFavoriteCollabs).FindOne(ctx, datastore.And(
		datastore.Eq("favoriteId", folder.FavoriteID),
		datastore.Eq("collaboratorAccountId", accountID),
	), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return doc.Role, nil
}

func (s Store) canEditFolder(ctx context.Context, ds datastore.Store, folder folderDoc, accountID string) (bool, error) {
	role, err := s.resolveFolderRole(ctx, ds, folder, accountID)
	if err != nil {
		return false, err
	}
	return role == api.RoleOwner || role == api.RoleEditor, nil
}

func (s Store) canViewFolder(ctx context.Context, ds datastore.Store, folder folderDoc, viewerAccountID string) (string, error) {
	role, err := s.resolveFolderRole(ctx, ds, folder, viewerAccountID)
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

func (s Store) appendCollabLog(ctx context.Context, ds datastore.Store, entry collabLogDoc) error {
	return ds.Collection(collectionFavoriteCollabLogs).InsertOne(ctx, entry)
}

func (s Store) GetFolderDetail(ctx context.Context, viewerAccountID string, favoriteID int64) (api.FolderDetail, error) {
	ds, err := s.ds()
	if err != nil {
		return api.FolderDetail{}, err
	}
	var folder folderDoc
	err = ds.Collection(collectionFavorites).FindOne(ctx, datastore.Eq("favoritesId", favoriteID), datastore.FindOneOptions{}, &folder)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.FolderDetail{}, api.ErrNotFound
	}
	if err != nil {
		return api.FolderDetail{}, err
	}
	role, err := s.canViewFolder(ctx, ds, folder, viewerAccountID)
	if err != nil {
		return api.FolderDetail{}, err
	}

	preview, total, err := s.queryItems(ctx, ds, api.ListItemsQuery{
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
		cnt, sErr := ds.Collection(collectionFavoriteSubs).Count(ctx, datastore.And(
			datastore.Eq("favoriteId", favoriteID),
			datastore.Eq("subscriberAccountId", viewerAccountID),
		))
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
	ds, err := s.ds()
	if err != nil {
		return api.Folder{}, false, err
	}
	var (
		out     folderDoc
		created bool
	)
	err = s.withTx(ctx, func(tx context.Context) error {
		foldersCol := ds.Collection(collectionFavorites)
		if err := foldersCol.FindOne(tx, datastore.Eq("favoritesId", favoriteID), datastore.FindOneOptions{}, &out); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if out.OwnerAccountID == subscriberAccountID {
			return api.ErrSelfOperation
		}
		if _, err := s.canViewFolder(tx, ds, out, subscriberAccountID); err != nil {
			return err
		}
		res, err := ds.Collection(collectionFavoriteSubs).UpdateOne(
			tx,
			datastore.And(datastore.Eq("favoriteId", favoriteID), datastore.Eq("subscriberAccountId", subscriberAccountID)),
			datastore.NewMutation().
				SetOnInsert("favoriteId", favoriteID).
				SetOnInsert("subscriberAccountId", subscriberAccountID).
				SetOnInsert("subscriberUid", subscriberUID).
				SetOnInsert("createdAt", now),
			true,
		)
		if err != nil && !errors.Is(err, datastore.ErrDuplicateKey) {
			return err
		}
		if res.Upserted > 0 {
			created = true
			if err := foldersCol.FindOneAndUpdate(
				tx,
				datastore.Eq("favoritesId", favoriteID),
				datastore.NewMutation().Inc("subscriberCount", int64(1)),
				datastore.FindOneAndUpdateOptions{ReturnAfter: true},
				&out,
			); err != nil {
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
	ds, err := s.ds()
	if err != nil {
		return err
	}
	return s.withTx(ctx, func(tx context.Context) error {
		deleted, err := ds.Collection(collectionFavoriteSubs).DeleteOne(tx, datastore.And(
			datastore.Eq("favoriteId", favoriteID),
			datastore.Eq("subscriberAccountId", subscriberAccountID),
		))
		if err != nil {
			return err
		}
		if deleted > 0 {
			_, err = ds.Collection(collectionFavorites).UpdateOne(
				tx,
				datastore.And(datastore.Eq("favoritesId", favoriteID), datastore.Gt("subscriberCount", int64(0))),
				datastore.NewMutation().Inc("subscriberCount", int64(-1)),
				false,
			)
			return err
		}
		return nil
	})
}

func (s Store) ListSubscriptions(ctx context.Context, subscriberAccountID string, page, pageSize int) ([]api.FolderSubscription, int64, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, 0, err
	}
	subsCol := ds.Collection(collectionFavoriteSubs)
	filter := datastore.Eq("subscriberAccountId", subscriberAccountID)
	total, err := subsCol.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.FolderSubscription{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	var subDocs []subscriptionDoc
	if err := subsCol.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("favoriteId")},
		Skip:  skip,
		Limit: int64(pageSize),
	}, &subDocs); err != nil {
		return nil, 0, err
	}
	if len(subDocs) == 0 {
		return []api.FolderSubscription{}, total, nil
	}
	ids := make([]int64, 0, len(subDocs))
	for _, sd := range subDocs {
		ids = append(ids, sd.FavoriteID)
	}
	var fDocs []folderDoc
	if err := ds.Collection(collectionFavorites).Find(ctx, datastore.In("favoritesId", ids), datastore.FindOptions{}, &fDocs); err != nil {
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
		if _, vErr := s.canViewFolder(ctx, ds, fd, subscriberAccountID); vErr != nil {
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
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	var folder folderDoc
	err = ds.Collection(collectionFavorites).FindOne(ctx, datastore.Eq("favoritesId", favoriteID), datastore.FindOneOptions{}, &folder)
	if errors.Is(err, datastore.ErrNotFound) {
		return nil, api.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	role, err := s.resolveFolderRole(ctx, ds, folder, viewerAccountID)
	if err != nil {
		return nil, err
	}
	if role == "" {
		return nil, api.ErrForbidden
	}
	var docs []collaboratorDoc
	if err := ds.Collection(collectionFavoriteCollabs).Find(
		ctx,
		datastore.Eq("favoriteId", favoriteID),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Asc("createdAt")}},
		&docs,
	); err != nil {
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
	ds, err := s.ds()
	if err != nil {
		return api.Collaborator{}, err
	}
	var saved collaboratorDoc
	err = s.withTx(ctx, func(tx context.Context) error {
		var folder folderDoc
		err := ds.Collection(collectionFavorites).FindOne(tx, datastore.Eq("favoritesId", favoriteID), datastore.FindOneOptions{}, &folder)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrNotFound
		}
		if err != nil {
			return err
		}
		if folder.OwnerAccountID != ownerAccountID {
			return api.ErrForbidden
		}
		err = ds.Collection(collectionFavoriteCollabs).FindOneAndUpdate(
			tx,
			datastore.And(datastore.Eq("favoriteId", favoriteID), datastore.Eq("collaboratorAccountId", target.AccountID)),
			datastore.NewMutation().
				Set("collaboratorUid", target.UID).
				Set("role", role).
				Set("addedByAccountId", ownerAccountID).
				Set("updatedAt", now).
				SetOnInsert("favoriteId", favoriteID).
				SetOnInsert("collaboratorAccountId", target.AccountID).
				SetOnInsert("createdAt", now),
			datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
			&saved,
		)
		if err != nil {
			return err
		}
		return s.appendCollabLog(tx, ds, collabLogDoc{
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
	ds, err := s.ds()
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
		err := ds.Collection(collectionFavorites).FindOne(tx, datastore.Eq("favoritesId", favoriteID), datastore.FindOneOptions{}, &folder)
		if errors.Is(err, datastore.ErrNotFound) {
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
		filter := datastore.And(datastore.Eq("favoriteId", favoriteID), datastore.Eq("collaboratorUid", targetUID))
		if targetAccountID != "" {
			filter = datastore.And(datastore.Eq("favoriteId", favoriteID), datastore.Eq("collaboratorAccountId", targetAccountID))
		}
		deleted, err := ds.Collection(collectionFavoriteCollabs).DeleteOne(tx, filter)
		if err != nil {
			return err
		}
		if deleted > 0 {
			return s.appendCollabLog(tx, ds, collabLogDoc{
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
	ds, err := s.ds()
	if err != nil {
		return nil, 0, err
	}
	var folder folderDoc
	err = ds.Collection(collectionFavorites).FindOne(ctx, datastore.Eq("favoritesId", favoriteID), datastore.FindOneOptions{}, &folder)
	if errors.Is(err, datastore.ErrNotFound) {
		return nil, 0, api.ErrNotFound
	}
	if err != nil {
		return nil, 0, err
	}
	if _, err := s.canViewFolder(ctx, ds, folder, viewerAccountID); err != nil {
		return nil, 0, err
	}
	col := ds.Collection(collectionFavoriteCollabLogs)
	filter := datastore.Eq("favoriteId", favoriteID)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.ActivityLog{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	var docs []collabLogDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("logId")},
		Skip:  skip,
		Limit: int64(pageSize),
	}, &docs); err != nil {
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
