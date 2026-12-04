package publication

import (
	"context"
	"time"
)

const recoveryTimeout = 3 * time.Second

// The synchronous repair rereads committed truth. The durable recheck also covers
// an outstanding request at a peer that applies after our response timeout.
func (s Service) reconcile(ctx context.Context, id int64) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recoveryTimeout)
	defer cancel()
	if err := s.Writes.Recheck(ctx, id); err != nil && s.Log != nil {
		s.Log.WarnContext(ctx, "video search recheck unavailable")
	}
	source, published, err := s.Writes.ReadAuthoritative(ctx, id)
	if err == nil {
		err = s.syncIndex(ctx, id, source, published)
	}
	if err != nil && s.Log != nil {
		s.Log.WarnContext(ctx, "video search index reconciliation failed")
	}
}
