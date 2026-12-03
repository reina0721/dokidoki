package store

import (
	"context"
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/api"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func project(doc map[string]any) api.Folder {
	field := func(k string) json.RawMessage {
		v, ok := doc[k]
		if !ok {
			return nil
		}
		raw, err := json.Marshal(v)
		if err != nil {
			return json.RawMessage{0xff}
		}
		return raw
	}
	return api.Folder{
		ID:         field("_id"),
		Revision:   field("__v"),
		Number:     field("favoritesId"),
		Creator:    field("creator"),
		Editors:    field("editor"),
		Title:      field("favoritesTitle"),
		Bio:        field("favoritesBio"),
		Cover:      field("favoritesCover"),
		Visibility: field("favoritesVisibility"),
		Opened:     field("favoritesCreateDateTime"),
		Created:    field("createDateTime"),
		Edited:     field("editDateTime"),
	}
}
func (s Store) Save(ctx context.Context, in api.NewFolder) (*api.Folder, error) {
	doc := bson.M{"_id": bson.NewObjectID(), "__v": 0, "creator": in.Creator, "editor": bson.A{}, "favoritesTitle": in.Title, "favoritesVisibility": -1, "favoritesCreateDateTime": in.At, "createDateTime": in.At, "editDateTime": in.At}
	if in.Bio.Present {
		doc["favoritesBio"] = in.Bio.Value
	}
	if in.Cover.Present {
		doc["favoritesCover"] = in.Cover.Value
	}
	if in.Visibility != nil {
		doc["favoritesVisibility"] = *in.Visibility
	}
	saved, err := s.CreateFavorites(ctx, doc)
	if err != nil {
		return nil, err
	}
	f := project(saved)
	return &f, nil
}
func (s Store) Folders(ctx context.Context, uid int64) ([]api.Folder, error) {
	rows, err := s.ListFavorites(ctx, uid)
	if err != nil || rows == nil {
		return nil, err
	}
	result := make([]api.Folder, len(rows))
	for i, row := range rows {
		result[i] = project(row)
	}
	return result, nil
}
