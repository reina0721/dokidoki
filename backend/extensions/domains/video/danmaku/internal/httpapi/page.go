package httpapi

import (
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
)

func present(row api.Message) map[string]any {
	result := map[string]any{}
	add := func(key string, v json.RawMessage) {
		if v != nil {
			result[key] = v
		}
	}
	add("_id", row.ID)
	add("UUID", row.Author)
	add("color", row.Color)
	add("editDateTime", row.Edited)
	add("enableRainbow", row.Rainbow)
	add("fontSize", row.FontSize)
	if row.Blocked != nil {
		result["isBlockedByOther"] = *row.Blocked
	}
	add("mode", row.Mode)
	add("text", row.Text)
	add("time", row.Time)
	add("uid", row.UID)
	add("uuid", row.UUID)
	add("videoId", row.VideoID)
	return result
}
func presentPage(page []api.Message) []map[string]any {
	if page == nil {
		return nil
	}
	result := make([]map[string]any, len(page))
	for i, r := range page {
		result[i] = present(r)
	}
	return result
}
