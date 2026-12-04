// Package runner coordinates bounded repair pages with a provider-owned lease.
package runner

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
)

var ErrRun = errors.New("maintenance database operation failed")

type Boundary interface {
	OwnCommit(context.Context, func(context.Context) error) error
}
type Runner struct {
	Store    port.Checkpoints
	Boundary Boundary
}

func result(r port.Repair, p port.Checkpoint) port.RepairResult {
	state := "clean"
	switch {
	case p.Invalid > 0:
		state = "invalid"
	case p.Changed > 0:
		state = "applied"
	case p.Pending > 0:
		state = "pending"
	}
	return port.RepairResult{ID: r.ID, Version: r.Version, State: state, Checked: p.Checked, Pending: p.Pending, Changed: p.Changed, Invalid: p.Invalid}
}

func (s Runner) inspect(ctx context.Context, r port.Repair) (port.Checkpoint, error) {
	p := port.Checkpoint{Owner: r.ID, Version: r.Version}
	for {
		var next port.Checkpoint
		var done bool
		err := s.Boundary.OwnCommit(ctx, func(sc context.Context) error {
			var err error
			next, done, err = r.Step(sc, p, port.Batch{Limit: port.MaxRepairBatch})
			return err
		})
		if err != nil {
			return p, err
		}
		p = next
		if done {
			return p, nil
		}
	}
}

func (s Runner) Claim(ctx context.Context, r port.Repair) (port.Lease, error) {
	var lease port.Lease
	owner := rand.Text()
	err := s.Boundary.OwnCommit(ctx, func(sc context.Context) error {
		var err error
		lease, err = s.Store.Claim(sc, r, owner)
		return err
	})
	if errors.Is(err, transaction.ErrCommitUnknown) {
		return port.Lease{}, err
	}
	if errors.Is(err, transaction.ErrUnique) || errors.Is(err, transaction.ErrConflict) {
		return port.Lease{}, port.ErrBusy
	}
	if err != nil {
		return port.Lease{}, err
	}
	return lease, nil
}

// Advance commits one owner's writes and the compare-and-swap on its checkpoint
// together. Neither the in-memory cursor nor the receipt advances on failure.
func (s Runner) Advance(ctx context.Context, r port.Repair, l *port.Lease) (bool, error) {
	var next port.Checkpoint
	var done bool
	err := s.Boundary.OwnCommit(ctx, func(sc context.Context) error {
		return s.Store.Advance(sc, *l, func(pageCtx context.Context) (port.Checkpoint, bool, error) {
			var err error
			next, done, err = r.Step(pageCtx, l.Progress, port.Batch{Apply: true, Limit: port.MaxRepairBatch})
			return next, done, err
		})
	})
	if err != nil {
		return false, err
	}
	l.Progress = next
	return done, nil
}

func (s Runner) apply(ctx context.Context, r port.Repair) (port.Checkpoint, error) {
	prior, err := s.Store.Read(ctx, r)
	if err != nil {
		return port.Checkpoint{}, err
	}
	if prior != nil && prior.Status == "complete" && prior.Version == r.Version {
		p, err := s.inspect(ctx, r)
		if err != nil || p.Invalid == prior.Progress.Invalid && p.Pending == 0 {
			return p, err
		}
	}
	lease, err := s.Claim(ctx, r)
	if err != nil {
		return port.Checkpoint{}, err
	}
	release := true
	defer func() {
		if release {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			defer cancel()
			_ = s.Store.Release(cleanup, lease)
		}
	}()
	for {
		done, err := s.Advance(ctx, r, &lease)
		// A live allocator can claim a missing counter after the read snapshot.
		if !errors.Is(err, transaction.ErrCommitUnknown) && (errors.Is(err, transaction.ErrUnique) || errors.Is(err, transaction.ErrConflict)) {
			done, err = s.Advance(ctx, r, &lease)
		}
		if err != nil {
			// Let a later claimant inspect durable progress after an uncertain commit.
			release = !errors.Is(err, transaction.ErrCommitUnknown)
			return lease.Progress, err
		}
		if done {
			release = false
			return lease.Progress, nil
		}
	}
}

func (s Runner) RunRepairs(ctx context.Context, mode string, repairs []port.Repair) ([]port.RepairResult, error) {
	if s.Store == nil || s.Boundary == nil || mode != "plan" && mode != "apply" && mode != "verify" {
		return nil, port.ErrRepairDefinition
	}
	seen := map[string]bool{}
	for _, r := range repairs {
		if !r.Valid() || seen[r.ID] {
			return nil, port.ErrRepairDefinition
		}
		seen[r.ID] = true
	}
	results := make([]port.RepairResult, 0, len(repairs))
	for _, r := range repairs {
		var p port.Checkpoint
		var err error
		if mode == "apply" {
			p, err = s.apply(ctx, r)
		} else {
			p, err = s.inspect(ctx, r)
		}
		if err != nil {
			if errors.Is(err, transaction.ErrCommitUnknown) {
				return results, errors.Join(ErrRun, transaction.ErrCommitUnknown)
			}
			if ctx.Err() != nil {
				return results, ctx.Err()
			}
			for _, known := range []error{port.ErrBusy, port.ErrLost, port.ErrRepairDefinition, context.Canceled, context.DeadlineExceeded} {
				if errors.Is(err, known) {
					return results, known
				}
			}
			return results, ErrRun
		}
		results = append(results, result(r, p))
	}
	return results, nil
}
