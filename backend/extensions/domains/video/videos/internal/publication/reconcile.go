package publication

import (
	"context"
	"errors"
	"time"
)

// RestoreIndex derives the desired projection from the primary inside the
// existing video transaction. The caller may fence this attempt after the read,
// including when the video is absent. A retry repeats both proof and projection.
func (s Service) RestoreIndex(ctx context.Context, id int64, fence func(context.Context) error) error {
	if s.Index == nil || s.Writes == nil {
		return errors.New("video search repair unavailable")
	}
	_, err := s.Writes.ChangeIndex(ctx, id, 0, "", Reconcile, func(tx context.Context, source IndexSource, published bool) error {
		if fence != nil {
			if err := fence(tx); err != nil {
				return err
			}
		}
		return s.syncIndex(tx, id, source, published)
	})
	return err
}

func (s Service) reconcile(ctx context.Context, id int64) {
	repair, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	var fence func(context.Context) error
	if s.Intents != nil {
		fence = func(tx context.Context) error { return s.Intents.Fence(tx, id) }
	}
	if err := s.RestoreIndex(repair, id, fence); err != nil && s.Log != nil {
		s.Log.WarnContext(repair, "video search index reconciliation failed")
	}
	// The preceding remote error or lost commit acknowledgement can still resolve
	// after the immediate repair. Preserve a durable recheck for the current truth.
	if s.Intents != nil {
		_ = s.Intents.Recheck(repair, id)
	}
}
