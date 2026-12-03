package httpapi

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/read"
	"net/http"
)

type readReply struct {
	Success     bool        `json:"success"`
	Message     string      `json:"message"`
	VideosCount *int        `json:"videosCount,omitempty"`
	Videos      *[]read.Row `json:"videos,omitempty"`
	Video       read.Row    `json:"video,omitempty"`
	Exist       *bool       `json:"exist,omitempty"`
	*visibility
}
type visibility struct {
	IsBlocked        bool `json:"isBlocked"`
	IsBlockedByOther bool `json:"isBlockedByOther"`
	IsHidden         bool `json:"isHidden"`
}

func blocked(v read.Visibility) string {
	if v.IsBlockedByOther {
		return "你与该用户已双向屏蔽"
	}
	return "你已屏蔽该用户"
}
func writePage(ctx context.Context, w http.ResponseWriter, codec VideoCodec, p read.Page) {
	rows := p.Rows
	if rows == nil {
		rows = []read.Row{}
	}
	n := len(rows)
	out := readReply{VideosCount: &n, Videos: &rows}
	if p.Visibility != nil {
		v := visibility(*p.Visibility)
		out.visibility = &v
	}
	result := transport.Succeeded
	switch p.State {
	case read.HomeLoaded:
		out.Message = "获取首页视频成功"
	case read.HomeFailed:
		result = transport.Failure(p.Err)
		out.Message = "获取首页视频时出现异常"
	case read.AuthorLoaded:
		out.Message = "根据 UID 获取视频成功"
		if n == 0 {
			out.Message = "该用户似乎未上传过视频"
		}
	case read.AuthorBlocked:
		out.Message = "根据 UID 获取视频失败，" + blocked(*p.Visibility)
	case read.AuthorUnavailable:
		result = transport.Failure(p.Err)
		out.Message = "根据 UID 获取视频失败，检索视频出错"
	case read.TagIDsMissing:
		result = transport.BusinessFailure
		out.Message = "无法通过 TAG ID 获取视频，请求参数不合法"
	case read.TagReadFailed:
		result = transport.Failure(p.Err)
		out.Message = "通过 TAG ID 搜索时出错，搜索视频出错"
	case read.TagsLoaded:
		out.Message = "通过 TAG ID 搜索视频成功"
		if n == 0 {
			out.Message = "通过 TAG ID 搜索未找到视频"
		}
	case read.SearchEmpty:
		result = transport.BusinessFailure
		out.Message = "使用关键字搜索视频失败，必要参数为空"
	case read.IndexUnavailable:
		result = transport.DependencyFailure
		out.Message = "使用关键字搜索视频失败，必要参数为空"
	case read.IndexFailed:
		result = transport.Failure(p.Err)
		out.Message = "使用关键字搜索视频失败，搜索失败"
	case read.NoMatches:
		out.Message = "使用关键字搜索视频成功，但搜索结果为空"
	case read.MatchingVideosFailed:
		result = transport.Failure(p.Err)
		out.Message = "使用关键字搜索视频失败，搜索到视频了，但是视频数据获取异常"
	case read.NoPublicMatches:
		out.Message = "使用关键字搜索视频成功，但没有已公开的视频"
	case read.MatchesLoaded:
		out.Message = "使用关键字搜索视频成功"
	default:
		result = transport.DependencyFailure
		out.Message = "使用关键字搜索视频失败，搜索失败"
	}
	out.Success = result == transport.Succeeded
	transport.ReportResult(ctx, result)
	codec.Write(w, out)
}
func writeExistence(ctx context.Context, w http.ResponseWriter, codec VideoCodec, r read.Existence) {
	if r.Err != nil {
		transport.ReportResult(ctx, transport.Failure(r.Err))
	}
	out := readReply{Exist: &r.Found, Success: r.Found, Message: "获取视频信息错误，视频不存在"}
	if r.Found {
		out.Message = "视频存在"
		transport.ReportResult(ctx, transport.Succeeded)
	} else {
		transport.ReportResult(ctx, transport.BusinessFailure)
	}
	codec.Write(w, out)
}
func writeDetail(ctx context.Context, w http.ResponseWriter, codec VideoCodec, r read.DetailResult) {
	state := visibility(r.Visibility)
	out := readReply{visibility: &state}
	switch r.State {
	case read.Restricted:
		out.Success = true
		out.Message = "视频页 - 未获取到视频，" + blocked(r.Visibility)
		transport.ReportResult(ctx, transport.Succeeded)
	case read.NoUploader, read.NoVideo:
		out.Message = "视频页 - 未获取到视频"
		transport.ReportResult(ctx, transport.BusinessFailure)
	case read.Loaded:
		info := r.Video["uploaderInfo"].(map[string]any)
		info["isSelf"], info["isFollowing"] = false, false
		if v := r.Viewer; v != nil {
			info["isSelf"], info["isFollowing"] = v.Self, v.Following
			r.Video["videoUpvoteCount"], r.Video["videoDownvoteCount"] = v.Votes.Upvotes, v.Votes.Downvotes
			r.Video["userHasUpvoted"], r.Video["userHasDownvoted"] = v.Votes.Upvoted, v.Votes.Downvoted
		}
		if r.Visit.Watch != nil || r.Visit.History != nil || r.Visit.Following != nil || r.Visit.Votes != nil {
			transport.ReportResult(ctx, transport.Degraded)
		}
		out.Success, out.Message, out.Video = true, "视频页 - 获取视频成功", r.Video
		transport.ReportResult(ctx, transport.Succeeded)
	default:
		out.Message = "视频页 - 视频查询失败"
		transport.ReportResult(ctx, transport.Failure(r.Err))
	}
	codec.Write(w, out)
}
