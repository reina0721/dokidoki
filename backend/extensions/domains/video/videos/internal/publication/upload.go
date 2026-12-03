package publication

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"

	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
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
func (s Service) Upload(ctx context.Context, uid int64, token string, in Input) UploadResult {
	if !s.PrepareVideoUpload(&in) {
		return UploadResult{State: UploadInvalid}
	}
	if *in.UploaderID != float64(uid) {
		return UploadResult{State: UploaderMismatch}
	}
	data, ok := s.videoUploadData(in, clock.Now(s.Clock).UnixMilli())
	if !ok {
		return UploadResult{State: InvalidTags}
	}
	id, err := s.Writes.SaveVideoUpload(ctx, uid, token, data)
	switch {
	case err == nil:
		return UploadResult{State: Uploaded, VideoID: id}
	case fault.Is(err, ErrActor):
		return UploadResult{State: MissingActor}
	case fault.Is(err, ErrVideoID):
		return UploadResult{State: MissingVideoID, Err: err}
	default:
		return UploadResult{State: UploadFailed, Err: err}
	}
}
