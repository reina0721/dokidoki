// Package migrations executes domain-declared sequence repairs on the primary.
package migrations

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

var (
	ErrBusy       = errors.New("maintenance lease is busy")
	ErrLost       = errors.New("maintenance lease lost")
	errDefinition = errors.New("invalid repair declaration or incompatible checkpoint")
	errRun        = errors.New("maintenance database operation failed")
	errRace       = errors.New("maintenance sequence changed concurrently")
)

func result(r maintenance.Repair, p progress) maintenance.RepairResult {
	state := "clean"
	switch {
	case p.Invalid > 0:
		state = "invalid"
	case p.Changed > 0:
		state = "applied"
	case p.Pending > 0:
		state = "pending"
	}
	return maintenance.RepairResult{ID: r.ID, Version: r.Version, State: state, Checked: p.Checked, Pending: p.Pending, Changed: p.Changed, Invalid: p.Invalid}
}

func inspect(ctx context.Context, db *mongo.Database, tx transaction.Transactor, r maintenance.Repair) (progress, error) {
	var p progress
	for {
		var committed progress
		var done bool
		err := tx.Within(ctx, func(sc context.Context) error {
			next := p
			end, err := step(sc, db, r, false, &next)
			if err == nil {
				committed, done = next, end
			}
			return err
		})
		if err != nil {
			return p, err
		}
		p = committed
		if done {
			return p, nil
		}
	}
}
func apply(ctx context.Context, db *mongo.Database, tx transaction.Transactor, r maintenance.Repair) (progress, error) {
	prior, err := current(ctx, db, r)
	if err != nil {
		return progress{}, err
	}
	if prior != nil && prior.Status == "complete" && prior.Version == r.Version {
		p, err := inspect(ctx, db, tx, r)
		if err != nil {
			return p, err
		}
		if p.Invalid == prior.Progress.Invalid && p.Pending == 0 {
			return p, nil
		}
	}
	c, err := claim(ctx, db, tx, r)
	if err != nil {
		return progress{}, err
	}
	finished := false
	defer func() {
		if !finished {
			release(ctx, db, c)
		}
	}()
	for {
		end, err := advance(ctx, db, tx, r, &c)
		// A concurrent native allocator can win the insert for a missing counter.
		// Retry once in a fresh snapshot. A different unique-index conflict stays visible.
		if mongo.IsDuplicateKeyError(err) || errors.Is(err, errRace) {
			end, err = advance(ctx, db, tx, r, &c)
		}
		if err != nil {
			return c.Progress, err
		}
		if end {
			finished = true
			return c.Progress, nil
		}
	}
}

func Run(ctx context.Context, db *mongo.Database, tx transaction.Transactor, mode string, repairs []maintenance.Repair) ([]maintenance.RepairResult, error) {
	if db == nil || tx == nil || mode != "plan" && mode != "apply" && mode != "verify" {
		return nil, errDefinition
	}
	seen := map[string]bool{}
	for _, r := range repairs {
		if !r.Valid() || seen[r.ID] {
			return nil, errDefinition
		}
		seen[r.ID] = true
	}
	results := make([]maintenance.RepairResult, 0, len(repairs))
	for _, r := range repairs {
		var p progress
		var err error
		if mode == "apply" {
			p, err = apply(ctx, db, tx, r)
		} else {
			p, err = inspect(ctx, db, tx, r)
		}
		if err != nil {
			if ctx.Err() != nil {
				return results, ctx.Err()
			}
			for _, known := range []error{ErrBusy, ErrLost, errDefinition, context.Canceled, context.DeadlineExceeded} {
				if errors.Is(err, known) {
					return results, known
				}
			}
			return results, errRun
		}
		results = append(results, result(r, p))
	}
	return results, nil
}
