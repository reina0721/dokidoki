package publication

import (
	"context"
	"time"
)

func (s Service) reconcile(ctx context.Context, id int64) {
	repair, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	err := s.Writes.ChangeIndex(repair, id, 0, "", Reconcile, func(tx context.Context, source IndexSource, published bool) error {
		return s.syncIndex(tx, id, source, published)
	})
	if err != nil {
		s.Log.WarnContext(repair, "video search index reconciliation failed", "videoId", id)
	}
}
