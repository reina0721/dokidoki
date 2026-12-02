package read

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"time"
)

func readVideoUID(value any) int64 {
	switch n := value.(type) {
	case int32:
		return int64(n)
	case int64:
		return n
	case float64:
		return int64(n)
	}
	return -1
}

func (v Service) Detail(ctx context.Context, id int64, uuid, token string) Reply {
	state := Visibility{}
	out := Reply{Visibility: &state}
	row, err := v.Store.Detail(ctx, id)
	if err != nil {
		out.Message = "视频页 - 视频查询失败"
		if errors.Is(err, api.ErrNotFound) {
			out.Message = "视频页 - 未获取到视频"
		}
		return out
	}
	author, _ := row["uploaderUUID"].(string)
	info, ok := row["uploaderInfo"].(map[string]any)
	if !ok {
		out.Message = "视频页 - 未获取到视频"
		return out
	}
	info["isSelf"], info["isFollowing"] = false, false
	uid, valid, err := v.session(ctx, uuid, token)
	if err != nil {
		out.Message = "视频页 - 视频查询失败"
		return out
	}
	if valid {
		state, err = v.visibility(ctx, uuid, author, readVideoUID(info["uid"]))
		if err != nil {
			out.Message = "视频页 - 视频查询失败"
			return out
		}
		if state.IsBlocked {
			out.Success = true
			out.Message = "视频页 - 未获取到视频，" + videoBlockMessage(state)
			return out
		}
		if uid > 0 {
			now := time.Now()
			if id != 0 {
				_ = v.History.RecordWatch(ctx, uuid, uid, id, now)
			}
			_ = v.History.RecordHistory(ctx, uuid, uid, id, now)
		}
		info["isSelf"], info["isFollowing"] = uuid == author, v.isFollowing(ctx, uuid, author)
		votes, _ := v.Votes.Votes(ctx, id, uuid)
		row["videoUpvoteCount"], row["videoDownvoteCount"] = votes.Upvotes, votes.Downvotes
		row["userHasUpvoted"], row["userHasDownvoted"] = votes.Upvoted, votes.Downvoted
	}
	out.Success = true
	out.Message = "视频页 - 获取视频成功"
	out.Video = row
	return out
}
