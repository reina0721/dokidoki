package maintenance

import (
	"context"
	"math"
	"time"
)

// Lease identifies a durable generation of one owner's repair. Only the
// checkpoint adapter interprets its own storage clock and expiry predicates.
type Lease struct {
	ID, Digest, Owner, Status string
	Version                   int
	Fence                     int64
	LeaseUntil                time.Time
	Progress                  Checkpoint
}

func (l Lease) Validate(r Repair) error {
	if l.ID != r.ID || l.Version < 1 || l.Version > r.Version || l.Fence < 1 || l.Fence == math.MaxInt64 || l.Owner == "" || l.LeaseUntil.IsZero() || l.Status != "running" && l.Status != "complete" {
		return ErrRepairDefinition
	}
	if l.Version == r.Version && (l.Digest != r.Definition || !r.Accepts(l.Progress)) {
		return ErrRepairDefinition
	}
	return nil
}

// Page executes the owner action with the transaction that will also persist its
// checkpoint. The provider may reserve write access before invoking it.
type Page func(context.Context) (Checkpoint, bool, error)

// Claim and Advance require the host's active transaction. Advance compares
// ownership, generation, expiry and the previous position before publishing the
// next page. Release can run independently after a failed or canceled page.
type Checkpoints interface {
	Read(context.Context, Repair) (*Lease, error)
	Claim(context.Context, Repair, string) (Lease, error)
	Advance(context.Context, Lease, Page) error
	Release(context.Context, Lease) error
}
