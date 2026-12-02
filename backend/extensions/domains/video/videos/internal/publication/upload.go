package publication

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"

	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"slices"
)

func (s Service) videoUploadData(in Input, now int64) (Submission, bool) {
	parts := slices.Clone(in.Parts)
	for i := range parts {
		if parts[i].ObjectID == "" {
			parts[i].ObjectID = s.NewPartID()
		}
	}
	tags := make([]TagSnapshot, 0, len(in.Tags))
	for _, tag := range in.Tags {
		if tag.TagID == nil {
			return Submission{}, false
		}
		snapshot := s.Tags.Snapshot(tag.snapshot(now))
		if !validSnapshot(snapshot) {
			return Submission{}, false
		}
		tags = append(tags, snapshot)
	}
	return Submission{Title: in.Title, Parts: parts, Image: in.Image, Duration: *in.Duration, Description: in.Description, Category: in.Category, Copyright: in.Copyright, PushToFeed: *in.PushToFeed, EnsureOriginal: *in.EnsureOriginal, Tags: tags, OriginalAuthor: in.OriginalAuthor, OriginalLink: in.OriginalLink, Now: now}, true
}
func (s Service) Upload(ctx context.Context, uid int64, token string, in Input) Reply {
	resp := Reply{Message: "上传时携带的参数不正确或搜索引擎客户端未连接"}
	if !s.PrepareVideoUpload(&in) {
		transport.ReportResult(ctx, transport.BusinessFailure)
		return resp
	}
	if *in.UploaderID != float64(uid) {
		transport.ReportResult(ctx, transport.BusinessFailure)
		resp.Message = "上传视频失败, 账户未对齐"
		return resp
	}
	resp.Message = "视频上传失败，数据无法导入数据库或搜索引擎"
	data, ok := s.videoUploadData(in, clock.Now(s.Clock).UnixMilli())
	if !ok {
		transport.ReportResult(ctx, transport.BusinessFailure)
		return resp
	}
	id, err := s.Writes.SaveVideoUpload(ctx, uid, token, data)
	switch {
	case err == nil:
		transport.ReportResult(ctx, transport.Succeeded)
		resp.Success = true
		resp.VideoID = id
		resp.Message = "视频上传成功"
	case fault.Is(err, ErrActor):
		transport.ReportResult(ctx, transport.BusinessFailure)
		resp.Message = "上传视频失败，UUID 不存在"
	case fault.Is(err, ErrVideoID):
		transport.ReportResult(ctx, transport.Failure(err))
		resp.Message = "视频上传失败，获取视频 ID 失败"
	default:
		transport.ReportResult(ctx, transport.Failure(err))
	}
	return resp
}
