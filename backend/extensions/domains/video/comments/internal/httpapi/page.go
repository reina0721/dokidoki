package httpapi

import (
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
)

func present(row api.Comment) map[string]any {
	result := map[string]any{}
	add := func(key string, v json.RawMessage) {
		if v != nil {
			result[key] = v
		}
	}
	add("_id", row.ID)
	add("UUID", row.Author)
	add("commentIndex", row.Index)
	add("commentRoute", row.Route)
	add("content", row.Content)
	add("downvoteCount", row.DownvoteCount)
	add("editDateTime", row.Edited)
	add("emitTime", row.Emitted)
	if row.Blocked != nil {
		result["isBlockedByOther"] = *row.Blocked
	}
	if row.Downvoted != nil {
		result["isDownvote"] = *row.Downvoted
	}
	if row.Upvoted != nil {
		result["isUpvote"] = *row.Upvoted
	}
	add("subComments", row.Children)
	add("subCommentsCount", row.ChildCount)
	add("text", row.Text)
	add("uid", row.UID)
	add("upvoteCount", row.UpvoteCount)
	add("userInfo", row.User)
	add("videoId", row.VideoID)
	return result
}
func presentPage(page []api.Comment) []map[string]any {
	if page == nil {
		return nil
	}
	result := make([]map[string]any, len(page))
	for i, r := range page {
		result[i] = present(r)
	}
	return result
}
