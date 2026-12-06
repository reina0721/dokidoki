package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

// Consumer-owned unnamed struct aliases (zero cross-domain Go imports).
type ResolvedVideo = struct {
	VideoUUID       string
	VideoID         int64
	ShortCode       string
	AuthorAccountID string
	AuthorUID       int64
	Published       bool
}

type VideoResolver interface {
	Resolve(ctx context.Context, ref string) (ResolvedVideo, bool, error)
}

type VideoCard = struct {
	VideoUUID       string
	VideoID         int64
	Title           string
	Cover           string
	Duration        float64
	AuthorAccountID string
	AuthorUID       int64
}

type VideoCards interface {
	BatchByRefs(ctx context.Context, refs []string) (map[string]VideoCard, error)
}

type AccountSummary = struct {
	AccountID string
	UID       int64
	Email     string
	Roles     []string
	CreatedAt int64
}

type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]AccountSummary, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]AccountSummary, error)
}

type Privacy interface {
	RelationshipPrivacy(context.Context, string) ([]struct{ Key, Visibility string }, error)
}

type Following interface {
	IsFollowing(context.Context, string, string) (bool, error)
}

type BlockRelations interface {
	BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error)
}

type Dependencies struct {
	Videos    VideoResolver
	Cards     VideoCards
	Accounts  AccountDirectory
	Privacy   Privacy
	Following Following
	Blocking  BlockRelations
}

type Store struct {
	conn dbconn.Connection
	tx   transaction.Transactor
	deps Dependencies
}

func New(conn dbconn.Connection, tx transaction.Transactor, deps ...Dependencies) Store {
	var d Dependencies
	if len(deps) > 0 {
		d = deps[0]
	}
	return Store{conn: conn, tx: tx, deps: d}
}

type folderDoc struct {
	FavoriteID     int64  `bson:"favoritesId"`
	OwnerAccountID string `bson:"ownerAccountId"`
	OwnerUID       int64  `bson:"creator"`
	Title          string `bson:"title"`
	Description    string `bson:"description,omitempty"`
	Cover          string `bson:"cover,omitempty"`
	Visibility     string `bson:"visibility"`
	CreatedAt      int64  `bson:"createdAt"`
	UpdatedAt      int64  `bson:"updatedAt"`
}

type favoriteItemDoc struct {
	FavoriteID int64  `bson:"favoriteId"`
	VideoUUID  string `bson:"videoUuid"`
	VideoID    int64  `bson:"videoId"`
	AddedAt    int64  `bson:"addedAt"`
}

func toAPIFolder(d folderDoc) api.Folder {
	vis := d.Visibility
	if vis == "" {
		vis = api.VisibilityPublic
	}
	return api.Folder{
		FavoriteID:     d.FavoriteID,
		OwnerAccountID: d.OwnerAccountID,
		OwnerUID:       d.OwnerUID,
		Title:          d.Title,
		Description:    d.Description,
		Cover:          d.Cover,
		Visibility:     vis,
		CreatedAt:      d.CreatedAt,
		UpdatedAt:      d.UpdatedAt,
	}
}

func (s Store) database() (*mongo.Database, error) {
	db := dbconn.Database(s.conn)
	if db == nil {
		return nil, errors.New("favorites database unavailable")
	}
	return db, nil
}

func (s Store) withTx(ctx context.Context, fn func(context.Context) error) error {
	if s.tx != nil {
		return s.tx.Within(ctx, fn)
	}
	return fn(ctx)
}

func (s Store) checkViewerAccess(ctx context.Context, targetAccountID string, targetUID int64, viewerAccountID string) error {
	if viewerAccountID == targetAccountID {
		return nil
	}
	if s.deps.Blocking != nil && viewerAccountID != "" {
		blocked, byOther, _, err := s.deps.Blocking.BlockRelations(ctx, viewerAccountID, targetAccountID, targetUID)
		if err != nil {
			return err
		}
		if blocked || byOther {
			return api.ErrPrivacyRestricted
		}
	}
	if s.deps.Privacy == nil {
		return nil
	}
	entries, err := s.deps.Privacy.RelationshipPrivacy(ctx, targetAccountID)
	if err != nil {
		var absent interface{ PrivacySettingsAbsent() bool }
		if errors.As(err, &absent) && absent.PrivacySettingsAbsent() {
			return nil
		}
		return err
	}
	vis := "public"
	for _, e := range entries {
		if e.Key == "favorites" && e.Visibility != "" {
			vis = e.Visibility
			break
		}
	}
	switch vis {
	case "public", "":
		return nil
	case "private":
		return api.ErrPrivacyRestricted
	case "followers":
		if viewerAccountID == "" || s.deps.Following == nil {
			return api.ErrPrivacyRestricted
		}
		ok, err := s.deps.Following.IsFollowing(ctx, viewerAccountID, targetAccountID)
		if err != nil {
			return err
		}
		if !ok {
			return api.ErrPrivacyRestricted
		}
		return nil
	default:
		return nil
	}
}

func (s Store) Create(ctx context.Context, in api.CreateFolderInput) (api.Folder, error) {
	var saved folderDoc
	err := s.withTx(ctx, func(tx context.Context) error {
		db, err := s.database()
		if err != nil {
			return err
		}
		id, err := next(tx, db)
		if err != nil {
			return err
		}
		saved = folderDoc{
			FavoriteID:     id,
			OwnerAccountID: in.OwnerAccountID,
			OwnerUID:       in.OwnerUID,
			Title:          in.Title,
			Description:    in.Description,
			Cover:          in.Cover,
			Visibility:     in.Visibility,
			CreatedAt:      in.Now,
			UpdatedAt:      in.Now,
		}
		_, err = db.Collection("favorites").InsertOne(tx, saved)
		return err
	})
	if err != nil {
		return api.Folder{}, err
	}
	return toAPIFolder(saved), nil
}

func (s Store) listFolders(ctx context.Context, filter bson.M, page, pageSize int, sortBy, sortOrder string) ([]api.Folder, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	col := db.Collection("favorites", options.Collection().SetReadPreference(readpref.SecondaryPreferred()))
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Folder{}, 0, nil
	}
	dir := int32(-1)
	if sortOrder == "asc" {
		dir = 1
	}
	sortField := "createdAt"
	switch sortBy {
	case "updatedAt":
		sortField = "updatedAt"
	case "favoriteId":
		sortField = "favoritesId"
	}
	sortSpec := bson.D{{Key: sortField, Value: dir}, {Key: "favoritesId", Value: dir}}
	skip := int64((page - 1) * pageSize)
	cur, err := col.Find(ctx, filter, options.Find().SetSort(sortSpec).SetSkip(skip).SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	var docs []folderDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Folder, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIFolder(d))
	}
	return out, total, nil
}

func (s Store) ListByOwner(ctx context.Context, q api.ListQuery) ([]api.Folder, int64, error) {
	return s.listFolders(ctx, bson.M{"ownerAccountId": q.OwnerAccountID}, q.Page, q.PageSize, q.SortBy, q.SortOrder)
}

func (s Store) ListPublicByUID(ctx context.Context, q api.PublicListQuery) ([]api.Folder, int64, error) {
	if s.deps.Accounts == nil {
		return nil, 0, errors.New("account directory unavailable")
	}
	target, found, err := s.deps.Accounts.ByUID(ctx, q.TargetUID)
	if err != nil {
		return nil, 0, err
	}
	if !found || target.AccountID == "" {
		return nil, 0, api.ErrTargetNotFound
	}
	if err := s.checkViewerAccess(ctx, target.AccountID, target.UID, q.ViewerAccountID); err != nil {
		return nil, 0, err
	}
	filter := bson.M{"ownerAccountId": target.AccountID}
	if q.ViewerAccountID != target.AccountID {
		filter["visibility"] = bson.M{"$in": bson.A{api.VisibilityPublic, ""}}
	}
	return s.listFolders(ctx, filter, q.Page, q.PageSize, q.SortBy, q.SortOrder)
}

func (s Store) Update(ctx context.Context, in api.UpdateFolderInput) (api.Folder, error) {
	db, err := s.database()
	if err != nil {
		return api.Folder{}, err
	}
	col := db.Collection("favorites")
	var existing folderDoc
	err = col.FindOne(ctx, bson.M{"favoritesId": in.FavoriteID}).Decode(&existing)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Folder{}, api.ErrNotFound
	}
	if err != nil {
		return api.Folder{}, err
	}
	if existing.OwnerAccountID != in.OwnerAccountID {
		return api.Folder{}, api.ErrForbidden
	}
	set := bson.M{"updatedAt": in.Now}
	if in.Title != nil {
		set["title"] = *in.Title
	}
	if in.Description != nil {
		set["description"] = *in.Description
	}
	if in.Cover != nil {
		set["cover"] = *in.Cover
	}
	if in.Visibility != nil {
		set["visibility"] = *in.Visibility
	}
	var updated folderDoc
	err = col.FindOneAndUpdate(
		ctx,
		bson.M{"favoritesId": in.FavoriteID, "ownerAccountId": in.OwnerAccountID},
		bson.M{"$set": set},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Folder{}, api.ErrNotFound
	}
	if err != nil {
		return api.Folder{}, err
	}
	return toAPIFolder(updated), nil
}

func (s Store) Delete(ctx context.Context, ownerAccountID string, favoriteID int64) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	col := db.Collection("favorites")
	var existing folderDoc
	err = col.FindOne(ctx, bson.M{"favoritesId": favoriteID}).Decode(&existing)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.ErrNotFound
	}
	if err != nil {
		return err
	}
	if existing.OwnerAccountID != ownerAccountID {
		return api.ErrForbidden
	}
	return s.withTx(ctx, func(tx context.Context) error {
		res, err := col.DeleteOne(tx, bson.M{"favoritesId": favoriteID, "ownerAccountId": ownerAccountID})
		if err != nil {
			return err
		}
		if res.DeletedCount == 0 {
			return api.ErrNotFound
		}
		_, err = db.Collection("favorite-items").DeleteMany(tx, bson.M{"favoriteId": favoriteID})
		return err
	})
}

func (s Store) AddVideo(ctx context.Context, ownerAccountID string, favoriteID int64, videoRef string, now int64) (api.FavoriteVideo, error) {
	if s.deps.Videos == nil {
		return api.FavoriteVideo{}, errors.New("video resolver unavailable")
	}
	db, err := s.database()
	if err != nil {
		return api.FavoriteVideo{}, err
	}
	var folder folderDoc
	err = db.Collection("favorites").FindOne(ctx, bson.M{"favoritesId": favoriteID}).Decode(&folder)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.FavoriteVideo{}, api.ErrNotFound
	}
	if err != nil {
		return api.FavoriteVideo{}, err
	}
	if folder.OwnerAccountID != ownerAccountID {
		return api.FavoriteVideo{}, api.ErrForbidden
	}
	v, found, err := s.deps.Videos.Resolve(ctx, videoRef)
	if err != nil {
		return api.FavoriteVideo{}, err
	}
	if !found || !v.Published {
		return api.FavoriteVideo{}, api.ErrVideoNotFound
	}
	itemsCol := db.Collection("favorite-items")
	_, err = itemsCol.UpdateOne(
		ctx,
		bson.M{"favoriteId": favoriteID, "videoUuid": v.VideoUUID},
		bson.M{
			"$setOnInsert": bson.M{
				"favoriteId": favoriteID,
				"videoUuid":  v.VideoUUID,
				"videoId":    v.VideoID,
				"addedAt":    now,
			},
		},
		options.UpdateOne().SetUpsert(true),
	)
	if err != nil && !mongo.IsDuplicateKeyError(err) {
		return api.FavoriteVideo{}, err
	}
	_, _ = db.Collection("favorites").UpdateOne(
		ctx,
		bson.M{"favoritesId": favoriteID, "ownerAccountId": ownerAccountID},
		bson.M{"$set": bson.M{"updatedAt": now}},
	)
	out := api.FavoriteVideo{
		FavoriteID:      favoriteID,
		VideoUUID:       v.VideoUUID,
		VideoID:         v.VideoID,
		AuthorAccountID: v.AuthorAccountID,
		AuthorUID:       v.AuthorUID,
		AddedAt:         now,
	}
	if s.deps.Cards != nil {
		if cards, cErr := s.deps.Cards.BatchByRefs(ctx, []string{v.VideoUUID}); cErr == nil {
			if c, ok := cards[v.VideoUUID]; ok {
				out.Title = c.Title
				out.Cover = c.Cover
				out.Duration = c.Duration
			}
		}
	}
	return out, nil
}

// AddVideoToDefault idempotently adds a published video to the user's earliest
// favorite folder, creating a default public folder when the user has none yet.
func (s Store) AddVideoToDefault(ctx context.Context, ownerAccountID string, ownerUID int64, videoRef string, now int64) (favoriteID int64, added bool, err error) {
	if s.deps.Videos == nil {
		return 0, false, errors.New("video resolver unavailable")
	}
	db, err := s.database()
	if err != nil {
		return 0, false, err
	}
	v, found, err := s.deps.Videos.Resolve(ctx, videoRef)
	if err != nil {
		return 0, false, err
	}
	if !found || !v.Published {
		return 0, false, api.ErrVideoNotFound
	}
	var folder folderDoc
	findErr := db.Collection("favorites").FindOne(
		ctx,
		bson.M{"ownerAccountId": ownerAccountID},
		options.FindOne().SetSort(bson.D{{Key: "createdAt", Value: 1}, {Key: "favoritesId", Value: 1}}),
	).Decode(&folder)
	switch {
	case findErr == nil:
		favoriteID = folder.FavoriteID
	case errors.Is(findErr, mongo.ErrNoDocuments):
		created, cErr := s.Create(ctx, api.CreateFolderInput{
			OwnerAccountID: ownerAccountID,
			OwnerUID:       ownerUID,
			Title:          "Default",
			Visibility:     api.VisibilityPublic,
			Now:            now,
		})
		if cErr != nil {
			return 0, false, cErr
		}
		favoriteID = created.FavoriteID
	default:
		return 0, false, findErr
	}
	res, err := db.Collection("favorite-items").UpdateOne(
		ctx,
		bson.M{"favoriteId": favoriteID, "videoUuid": v.VideoUUID},
		bson.M{
			"$setOnInsert": bson.M{
				"favoriteId": favoriteID,
				"videoUuid":  v.VideoUUID,
				"videoId":    v.VideoID,
				"addedAt":    now,
			},
		},
		options.UpdateOne().SetUpsert(true),
	)
	if err != nil && !mongo.IsDuplicateKeyError(err) {
		return 0, false, err
	}
	if res != nil && res.UpsertedCount > 0 {
		added = true
		// Best-effort folder mtime update after item insertion succeeds.
		_, _ = db.Collection("favorites").UpdateOne(
			ctx,
			bson.M{"favoritesId": favoriteID, "ownerAccountId": ownerAccountID},
			bson.M{"$set": bson.M{"updatedAt": now}},
		)
	}
	return favoriteID, added, nil
}

func (s Store) RemoveVideo(ctx context.Context, ownerAccountID string, favoriteID int64, videoRef string, now int64) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	var folder folderDoc
	err = db.Collection("favorites").FindOne(ctx, bson.M{"favoritesId": favoriteID}).Decode(&folder)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.ErrNotFound
	}
	if err != nil {
		return err
	}
	if folder.OwnerAccountID != ownerAccountID {
		return api.ErrForbidden
	}
	videoUUID := videoRef
	if s.deps.Videos != nil {
		if v, found, rErr := s.deps.Videos.Resolve(ctx, videoRef); rErr == nil && found && v.VideoUUID != "" {
			videoUUID = v.VideoUUID
		}
	}
	if _, err := db.Collection("favorite-items").DeleteOne(ctx, bson.M{"favoriteId": favoriteID, "videoUuid": videoUUID}); err != nil {
		return err
	}
	_, _ = db.Collection("favorites").UpdateOne(
		ctx,
		bson.M{"favoritesId": favoriteID, "ownerAccountId": ownerAccountID},
		bson.M{"$set": bson.M{"updatedAt": now}},
	)
	return nil
}

func (s Store) ListVideos(ctx context.Context, viewerAccountID string, favoriteID int64, page, pageSize int) ([]api.FavoriteVideo, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	var folder folderDoc
	err = db.Collection("favorites", options.Collection().SetReadPreference(readpref.SecondaryPreferred())).
		FindOne(ctx, bson.M{"favoritesId": favoriteID}).Decode(&folder)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, 0, api.ErrNotFound
	}
	if err != nil {
		return nil, 0, err
	}
	if folder.OwnerAccountID != viewerAccountID {
		vis := folder.Visibility
		if vis == "" {
			vis = api.VisibilityPublic
		}
		if vis != api.VisibilityPublic {
			return nil, 0, api.ErrForbidden
		}
		if err := s.checkViewerAccess(ctx, folder.OwnerAccountID, folder.OwnerUID, viewerAccountID); err != nil {
			return nil, 0, err
		}
	}
	itemsCol := db.Collection("favorite-items", options.Collection().SetReadPreference(readpref.SecondaryPreferred()))
	filter := bson.M{"favoriteId": favoriteID}
	total, err := itemsCol.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.FavoriteVideo{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	cur, err := itemsCol.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "addedAt", Value: -1}, {Key: "videoUuid", Value: -1}}).
		SetSkip(skip).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	var docs []favoriteItemDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	refs := make([]string, 0, len(docs))
	out := make([]api.FavoriteVideo, 0, len(docs))
	for _, d := range docs {
		refs = append(refs, d.VideoUUID)
		out = append(out, api.FavoriteVideo{
			FavoriteID: d.FavoriteID,
			VideoUUID:  d.VideoUUID,
			VideoID:    d.VideoID,
			AddedAt:    d.AddedAt,
		})
	}
	if s.deps.Cards != nil && len(refs) > 0 {
		if cards, cErr := s.deps.Cards.BatchByRefs(ctx, refs); cErr == nil {
			for i := range out {
				if c, ok := cards[out[i].VideoUUID]; ok {
					out[i].VideoID = c.VideoID
					out[i].Title = c.Title
					out[i].Cover = c.Cover
					out[i].Duration = c.Duration
					out[i].AuthorAccountID = c.AuthorAccountID
					out[i].AuthorUID = c.AuthorUID
				}
			}
		}
	}
	return out, total, nil
}
