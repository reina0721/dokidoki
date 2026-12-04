package compensation

import "context"

// A live reliable sender may retry an unconfirmed write. Once its CAS has a
// known result, it must never run again, even if a newer sender later restores
// this same old generation. Discard the in-memory before-image at that point.
func Once(restore func(context.Context) (bool, error)) func(context.Context) (bool, error) {
	permit := make(chan struct{}, 1)
	var matched bool
	return func(ctx context.Context) (bool, error) {
		select {
		case permit <- struct{}{}:
		case <-ctx.Done():
			return false, ctx.Err()
		}
		defer func() { <-permit }()
		if restore == nil {
			return matched, nil
		}
		m, err := restore(ctx)
		if err == nil {
			matched, restore = m, nil
		}
		return m, err
	}
}
