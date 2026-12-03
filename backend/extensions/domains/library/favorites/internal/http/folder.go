package httpapi

import (
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/api"
)

func present(f api.Folder) map[string]json.RawMessage {
	r := map[string]json.RawMessage{}
	if f.ID != nil {
		r["_id"] = f.ID
	}
	if f.Revision != nil {
		r["__v"] = f.Revision
	}
	if f.Number != nil {
		r["favoritesId"] = f.Number
	}
	if f.Creator != nil {
		r["creator"] = f.Creator
	}
	if f.Editors != nil {
		r["editor"] = f.Editors
	}
	if f.Title != nil {
		r["favoritesTitle"] = f.Title
	}
	if f.Bio != nil {
		r["favoritesBio"] = f.Bio
	}
	if f.Cover != nil {
		r["favoritesCover"] = f.Cover
	}
	if f.Visibility != nil {
		r["favoritesVisibility"] = f.Visibility
	}
	if f.Opened != nil {
		r["favoritesCreateDateTime"] = f.Opened
	}
	if f.Created != nil {
		r["createDateTime"] = f.Created
	}
	if f.Edited != nil {
		r["editDateTime"] = f.Edited
	}
	return r
}
func presentFolders(rows []api.Folder) []map[string]json.RawMessage {
	if rows == nil {
		return nil
	}
	result := make([]map[string]json.RawMessage, len(rows))
	for i, v := range rows {
		result[i] = present(v)
	}
	return result
}
