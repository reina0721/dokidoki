package publication

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
)

var pendingRead = audit.Define("video.pending.read")

func (s Service) Pending(ctx context.Context, uid *int64) QueuePage {
	rows, err := s.Queue.PendingVideoList(ctx)
	if s.Audit != nil {
		outcome := audit.Succeeded
		if err != nil {
			outcome = audit.Failed
		}
		event := audit.Event{Action: pendingRead, Outcome: outcome}
		if uid != nil {
			event.Actor = audit.UID(*uid)
		}
		audit.Emit(ctx, s.Audit, event)
	}
	return QueuePage{Rows: rows, Err: err}
}
