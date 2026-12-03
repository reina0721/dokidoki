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
	attempted := false
	var generation int64
	// Direct embeddings can call Review inside a larger transaction. Only a
	// store that owns the outer commit can acknowledge its durable generation.
	bookCtx, ownsCommit := ctx, false
	if s.Intents != nil {
		if scope, ok := s.Writes.(interface {
			IndexCompletionContext(context.Context) (context.Context, bool)
		}); ok {
			bookCtx, ownsCommit = scope.IndexCompletionContext(ctx)
		}
	}
	change := Approve
	if remove {
		change = Remove
	}
	changed, err := s.Writes.ChangeIndex(ctx, id, uid, token, change, func(tx context.Context, source IndexSource, published bool) error {
		if s.Intents != nil {
			if err := s.Intents.Fence(tx, id); err != nil {
				return err
			}
			// A retry may follow a completed repair or another request. Every
			// outbound attempt needs its own independently durable generation.
			next, err := s.Intents.Intent(bookCtx, id)
			if err != nil {
				return err
			}
			generation = next
		}
		attempted = true
		return s.syncIndex(tx, id, source, published)
	})
	if err == nil {
		if s.Intents != nil && ownsCommit && generation != 0 {
			confirmed, err := s.Intents.Confirm(bookCtx, id, generation)
			if err == nil && !confirmed {
				_ = s.Intents.Recheck(bookCtx, id)
			}
		}
		resp.State = Reviewed
		resp.Decision = audit.Unchanged
		if changed {
			resp.Decision = audit.Succeeded
		}
		return resp
	}
	if attempted {
		s.reconcile(bookCtx, id)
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
