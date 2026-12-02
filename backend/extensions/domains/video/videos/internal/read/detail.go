package read

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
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
		if fault.Is(err, api.ErrNotFound) {
			transport.ReportResult(ctx, transport.BusinessFailure)
			out.Message = "视频页 - 未获取到视频"
		} else {
			transport.ReportResult(ctx, transport.Failure(err))
		}
		return out
	}
	author, _ := row["uploaderUUID"].(string)
	info, ok := row["uploaderInfo"].(map[string]any)
	if !ok {
		transport.ReportResult(ctx, transport.BusinessFailure)
		out.Message = "视频页 - 未获取到视频"
		return out
	}
	info["isSelf"], info["isFollowing"] = false, false
	uid, valid, err := v.session(ctx, uuid, token)
	if err != nil {
		transport.ReportResult(ctx, transport.Failure(err))
		out.Message = "视频页 - 视频查询失败"
		return out
	}
	if valid {
		state, err = v.visibility(ctx, uuid, author, readVideoUID(info["uid"]))
		if err != nil {
			transport.ReportResult(ctx, transport.Failure(err))
			out.Message = "视频页 - 视频查询失败"
			return out
		}
		if state.IsBlocked {
			transport.ReportResult(ctx, transport.Succeeded)
			out.Success = true
			out.Message = "视频页 - 未获取到视频，" + videoBlockMessage(state)
			return out
		}
		if uid > 0 && admission.AllowOrigin(ctx, v.Admission, admission.Guarded) {
			now := clock.Now(v.Clock)
			if id != 0 {
				if err := v.History.RecordWatch(ctx, uuid, uid, id, now); err != nil {
					transport.ReportResult(ctx, transport.Degraded)
				}
			}
			if err := v.History.RecordHistory(ctx, uuid, uid, id, now); err != nil {
				transport.ReportResult(ctx, transport.Degraded)
			}
		}
		info["isSelf"], info["isFollowing"] = uuid == author, v.isFollowing(ctx, uuid, author)
		votes, err := v.Votes.Votes(ctx, id, uuid)
		if err != nil {
			transport.ReportResult(ctx, transport.Degraded)
		}
		row["videoUpvoteCount"], row["videoDownvoteCount"] = votes.Upvotes, votes.Downvotes
		row["userHasUpvoted"], row["userHasDownvoted"] = votes.Upvoted, votes.Downvoted
	}
	transport.ReportResult(ctx, transport.Succeeded)
	out.Success = true
	out.Message = "视频页 - 获取视频成功"
	out.Video = row
	return out
}
