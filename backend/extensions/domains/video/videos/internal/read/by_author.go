package read

import (
	"context"
)

func (v Service) ByAuthor(ctx context.Context, uid int64, uuid, token string) Reply {
	state := Visibility{}
	fail := func() Reply {
		out := videoList(false, "根据 UID 获取视频失败，检索视频出错", nil)
		out.Visibility = &state
		return out
	}
	_, valid, err := v.session(ctx, uuid, token)
	if err != nil {
		return fail()
	}
	if valid {
		author, _, _, err := v.Accounts.LookupAccount(ctx, Subject{UID: &uid}, "")
		if err != nil {
			return fail()
		}
		state, err = v.visibility(ctx, uuid, author, uid)
		if err != nil {
			return fail()
		}
		if state.IsBlocked {
			out := videoList(true, "根据 UID 获取视频失败，"+videoBlockMessage(state), nil)
			out.Visibility = &state
			return out
		}
	}
	rows, err := v.Store.ByAuthor(ctx, uid)
	out := videoList(true, "根据 UID 获取视频成功", rows)
	if err != nil {
		out = videoList(false, "根据 UID 获取视频失败，检索视频出错", nil)
	} else if len(rows) == 0 {
		out.Message = "该用户似乎未上传过视频"
	}
	out.Visibility = &state
	return out
}
