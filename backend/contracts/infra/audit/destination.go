package audit

import (
	"context"
	"errors"
	"time"
)

// Destination persists facts in the selected business transaction domain.
// Prepare verifies the destination and its privileges before a journal opens.
type Destination interface {
	Enabled() bool
	Prepare(context.Context) (DestinationIdentity, error)
	RequireJoined(context.Context) error
	Append(context.Context, Fact) error
}

// DestinationIdentity pins a journal to the deployment and the physical store.
// Legacy is the name saved by older journals. Explicit confirms the operator
// supplied a logical ID when adopting an old journal with pending receipts.
type DestinationIdentity struct {
	Logical, Physical, Legacy string
	Explicit                  bool
}

var ErrFactConflict = errors.New("audit fact identifier conflict")

// SameFact retains the original delivery identity. Retry timestamps do not
// extend an existing fact's retention window.
func SameFact(f, g Fact) bool {
	return f.ID == g.ID && f.CorrelationID == g.CorrelationID && f.Action == g.Action && f.Actor == g.Actor && f.Object == g.Object && f.Outcome == g.Outcome
}
func Confirmation(now time.Time, days int) (time.Time, time.Time) {
	at := now.UTC().Truncate(time.Millisecond)
	return at, at.AddDate(0, 0, days)
}
