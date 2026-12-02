package read

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

func (v Service) ByAuthor(ctx context.Context, uid int64, uuid, token string) Reply {
	state := Visibility{}
	fail := func(err error) Reply {
		out := videoList(ctx, transport.Failure(err), "根据 UID 获取视频失败，检索视频出错", nil)
		out.Visibility = &state
		return out
	}
	_, valid, err := v.session(ctx, uuid, token)
	if err != nil {
		return fail(err)
	}
	if valid {
		author, _, _, err := v.Accounts.LookupAccount(ctx, Subject{UID: &uid}, "")
		if err != nil {
			return fail(err)
		}
		state, err = v.visibility(ctx, uuid, author, uid)
		if err != nil {
			return fail(err)
		}
		if state.IsBlocked {
			out := videoList(ctx, transport.Succeeded, "根据 UID 获取视频失败，"+videoBlockMessage(state), nil)
			out.Visibility = &state
			return out
		}
	}
	rows, err := v.Store.ByAuthor(ctx, uid)
	if err != nil {
		return fail(err)
	}
	out := videoList(ctx, transport.Succeeded, "根据 UID 获取视频成功", rows)
	if len(rows) == 0 {
		out.Message = "该用户似乎未上传过视频"
	}
	out.Visibility = &state
	return out
}
