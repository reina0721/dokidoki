package folders

import "context"

func (s Service) Folders(ctx context.Context, uid int64, token string) Reply {
	if !s.signed(ctx, uid, token) {
		return Reply{Message: "获取收藏夹失败，用户校验失败"}
	}
	rows, err := s.Store.ListFavorites(ctx, uid)
	if err != nil {
		return Reply{Message: "获取收藏夹失败，请求收藏夹数据时出错"}
	}
	message := "获取收藏夹列表成功"
	if len(rows) == 0 {
		message = "收藏夹列表为空"
	}
	return Reply{true, message, rows}
}
