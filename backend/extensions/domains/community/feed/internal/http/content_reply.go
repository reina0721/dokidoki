package httpapi

import "github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/content"

type FeedReply struct {
	Success  bool   `json:"success"`
	Message  string `json:"message"`
	IsLonely any    `json:"isLonely,omitempty"`
	Result   any    `json:"result,omitempty"`
}
type FeedContent struct {
	Count   int64            `json:"count"`
	Content []map[string]any `json:"content"`
}

func renderContent(page content.Page) FeedReply {
	out := FeedReply{IsLonely: false}
	switch page.Outcome {
	case content.InvalidPage:
		out.Message = "获取动态内容失败，参数不合法"
	case content.SessionRejected:
		out.Message = "获取动态内容失败，非法用户"
	case content.AuthorReadFailed, content.NoAuthors:
		reason, absent, failed := "noFollowing", "你没有关注任何用户", "获取动态内容失败，查询用户关注的用户失败"
		if page.Grouped {
			reason, absent, failed = "noUserInFeedGroup", "你选择动态分组中没有用户", "获取动态内容失败，查询动态分组中的用户失败"
		}
		out.IsLonely = map[string]bool{reason: true}
		if page.Outcome == content.NoAuthors {
			out.Success, out.Message, out.Result = true, absent, FeedContent{Content: []map[string]any{}}
		} else {
			out.Message = failed
		}
	case content.PageLoaded:
		out.Success, out.Message, out.Result = true, "获取动态内容成功", FeedContent{Count: page.Count, Content: page.Rows}
		if page.Count == 0 {
			out.Message = "获取动态内容成功，长度为零"
		}
	default:
		out.Message = "获取动态内容失败，查询视频数据失败"
	}
	return out
}
