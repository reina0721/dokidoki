package media

import "context"

// Completion is an observed, immutable object version. Object is the opaque
// media ID consumed by existing clients. No signed destination is persisted.
type Completion struct {
	ReservationID, Owner, Purpose, Object, Version, Playback string
	Bytes                                                    int64
}
type CompletionVerifier interface {
	VerifyCompletion(context.Context, string) (Completion, error)
}
