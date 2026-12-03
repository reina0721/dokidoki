package httpapi

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
	"net/http"
)

type videoIDInput struct {
	VideoID float64 `json:"videoId"`
}

func rejected(codec VideoCodec, message string) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) { codec.Encode(w, map[string]any{"success": false, "message": message}) }
}
func prepared[T any](w http.ResponseWriter, r *http.Request, codec VideoCodec, invalid string, act func(T) (func(), bool)) (func(), bool) {
	var body T
	typed, ok := codec.Decode(w, r, &body, true)
	if !ok {
		return nil, false
	}
	if typed {
		if f, valid := act(body); valid {
			return f, true
		}
	}
	transport.ReportResult(r.Context(), transport.BusinessFailure)
	codec.Write(w, managementReply{Message: invalid})
	return nil, false
}

type managementReply struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	VideoID int64  `json:"videoId,omitempty"`
}
type pendingReply struct {
	Success bool             `json:"success"`
	Message string           `json:"message"`
	Count   int              `json:"videosCount"`
	Videos  []map[string]any `json:"videos"`
}

func renderPending(ctx context.Context, r publication.QueuePage) pendingReply {
	out := pendingReply{Videos: []map[string]any{}}
	result := transport.BusinessFailure
	switch {
	case r.Err != nil:
		result = transport.Failure(r.Err)
		out.Message = "获取待审核视频列表失败，未获取到视频"
	case len(r.Rows) == 0:
		out.Message = "获取待审核视频列表失败，视频数量为 0"
	default:
		result = transport.Succeeded
		out.Success, out.Message, out.Count, out.Videos = true, "获取待审核视频成功", len(r.Rows), r.Rows
	}
	transport.ReportResult(ctx, result)
	return out
}
func renderReview(ctx context.Context, r publication.ReviewResult) managementReply {
	result := transport.BusinessFailure
	out := managementReply{}
	switch r.State {
	case publication.ReviewInvalid:
		out.Message = "通过一个待审核视频失败，参数校验失败"
		if r.Remove {
			out.Message = "删除一个视频失败，参数不合法"
		}
	case publication.IndexUnavailable:
		result = transport.DependencyFailure
		out.Message = "通过待审核视频失败，搜索服务不可用，请重试"
		if r.Remove {
			out.Message = "删除一个视频失败，参数不合法"
		}
	case publication.InvalidVideoID, publication.VideoMissing:
		out.Message = "通过待审核视频失败，视频不存在"
		if r.Remove {
			out.Message = "删除一个视频失败，查询视频数据失败"
		}
	case publication.Reviewed:
		result = transport.Succeeded
		out.Success = true
		out.Message = "通过待审核视频成功"
		if r.Remove {
			out.Message = "删除视频成功"
		}
	case publication.ArchiveFailed:
		out.Message = "删除一个视频失败，保存副本失败"
	case publication.ActorMissing:
		out.Message = "通过一个待审核视频时出错，请求更新时出错"
		if r.Remove {
			out.Message = "删除一个视频失败，adminUUID 不存在"
		}
	default:
		result = transport.Failure(r.Err)
		out.Message = "通过一个待审核视频时出错，请求更新时出错"
		if r.Remove {
			out.Message = "删除一个视频失败，删除视频失败"
		}
	}
	transport.ReportResult(ctx, result)
	return out
}
func renderUpload(ctx context.Context, r publication.UploadResult) managementReply {
	out := managementReply{}
	result := transport.BusinessFailure
	switch r.State {
	case publication.UploadInvalid:
		out.Message = "上传时携带的参数不正确或搜索引擎客户端未连接"
	case publication.UploaderMismatch:
		out.Message = "上传视频失败, 账户未对齐"
	case publication.InvalidTags:
		out.Message = "视频上传失败，数据无法导入数据库或搜索引擎"
	case publication.Uploaded:
		result = transport.Succeeded
		out.Success, out.Message, out.VideoID = true, "视频上传成功", r.VideoID
	case publication.MissingActor:
		out.Message = "上传视频失败，UUID 不存在"
	case publication.MissingVideoID:
		result = transport.Failure(r.Err)
		out.Message = "视频上传失败，获取视频 ID 失败"
	default:
		result = transport.Failure(r.Err)
		out.Message = "视频上传失败，数据无法导入数据库或搜索引擎"
	}
	transport.ReportResult(ctx, result)
	return out
}
