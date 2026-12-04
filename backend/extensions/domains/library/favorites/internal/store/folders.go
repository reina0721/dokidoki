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
)

type Store struct {
	conn dbconn.Connection
	tx   transaction.Transactor
}

func New(conn dbconn.Connection, tx transaction.Transactor) Store { return Store{conn: conn, tx: tx} }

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

func (s Store) Create(ctx context.Context, in api.CreateFolderInput) (api.Folder, error) {
	var saved folderDoc
	err := s.tx.Within(ctx, func(tx context.Context) error {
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

func (s Store) ListByOwner(ctx context.Context, q api.ListQuery) ([]api.Folder, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	col := db.Collection("favorites")
	filter := bson.M{"ownerAccountId": q.OwnerAccountID}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Folder{}, 0, nil
	}
	dir := int32(-1)
	if q.SortOrder == "asc" {
		dir = 1
	}
	sortField := "createdAt"
	switch q.SortBy {
	case "updatedAt":
		sortField = "updatedAt"
	case "favoriteId":
		sortField = "favoritesId"
	}
	sortSpec := bson.D{{Key: sortField, Value: dir}, {Key: "favoritesId", Value: dir}}
	skip := int64((q.Page - 1) * q.PageSize)
	cur, err := col.Find(ctx, filter, options.Find().SetSort(sortSpec).SetSkip(skip).SetLimit(int64(q.PageSize)))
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
	res, err := col.DeleteOne(ctx, bson.M{"favoritesId": favoriteID, "ownerAccountId": ownerAccountID})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return api.ErrNotFound
	}
	return nil
}
