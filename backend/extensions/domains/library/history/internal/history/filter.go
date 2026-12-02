package history

import (
	"context"
	"unicode/utf16"
)

func (s Service) History(ctx context.Context, uid int64, token, title string) Reply {
	units := 0
	for _, r := range title {
		units += utf16.RuneLen(r)
		if units > 200 {
			return Reply{Message: "获取用户浏览历史时出错，请求参数不合法"}
		}
	}
	ok, err := s.Accounts.ValidSession(ctx, Subject{UID: &uid}, token)
	if err != nil || !ok {
		return Reply{Message: "获取用户浏览历史时出错，用户校验失败"}
	}
	rows, err := s.Filter.FilterBrowsingHistory(ctx, uid, title)
	if err != nil {
		return Reply{Message: "获取用户浏览历史时出错，获取用户浏览历史数据失败"}
	}
	message := "获取用户浏览历史成功"
	if len(rows) == 0 {
		message = "用户的浏览历史为空"
	}
	return Reply{true, message, rows}
}
