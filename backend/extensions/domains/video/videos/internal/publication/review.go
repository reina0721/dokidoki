package publication

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"math"
	"strconv"
)

func (s Service) Indexed() bool { return s.Index != nil && s.Index.Enabled() }
func (s Service) Review(ctx context.Context, uid int64, token string, requested float64, remove bool) (resp ReviewResult) {
	resp = ReviewResult{State: ReviewInvalid, Decision: audit.Denied, Remove: remove}
	if s.Audit != nil {
		defer func() {
			action := approveVideo
			if remove {
				action = deleteVideo
			}
			event := audit.Event{Action: action, Actor: audit.UID(uid), Outcome: resp.Decision}
			if math.Trunc(requested) == requested && requested <= float64(1<<53-1) {
				event.Object = audit.Ref("video", strconv.FormatInt(int64(requested), 10))
			}
			audit.Emit(ctx, s.Audit, event)
		}()
	}
	if requested <= 0 {
		return resp
	}
	if !s.Indexed() {
		resp.State, resp.Decision = IndexUnavailable, audit.Failed
		return resp
	}
	if math.Trunc(requested) != requested || requested > float64(1<<53-1) {
		resp.State = InvalidVideoID
		return resp
	}
	id := int64(requested)
	change := Approve
	if remove {
		change = Remove
	}
	plan, err := s.Writes.PrepareModeration(ctx, id, uid, token, change)
	var changed bool
	if err == nil {
		err = s.syncIndex(ctx, id, plan.Proof.Source, !remove)
		if err == nil {
			changed, err = s.Writes.CommitModeration(ctx, id, uid, token, change, plan)
		}
		if err != nil {
			s.reconcile(ctx, id)
		}
	}
	if err == nil {
		resp.State = Reviewed
		resp.Decision = audit.Unchanged
		if changed {
			resp.Decision = audit.Succeeded
		}
		return resp
	}
	resp.Decision = audit.Failed
	switch {
	case fault.Is(err, api.ErrNotFound):
		resp.State, resp.Decision = VideoMissing, audit.Denied
	case fault.Is(err, ErrArchive):
		resp.State = ArchiveFailed
	case fault.Is(err, ErrActor):
		resp.State, resp.Decision = ActorMissing, audit.Denied
	default:
		resp.State, resp.Err = ReviewFailed, err
	}
	if audit.WriteFailure(err) == audit.Unconfirmed {
		resp.Decision = audit.Unconfirmed
	}
	return resp
}

var approveVideo = audit.Define("video.approve")
var deleteVideo = audit.Define("video.delete")
