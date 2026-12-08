// Package repair executes domain-declared maintenance repairs using a durable,
// fenced checkpoint ledger over contracts/infra/datastore.
package repair

import (
	"context"
	"crypto/rand"
	"errors"
	"math"
	"slices"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
)

const (
	ledgerName    = "maintenance-checkpoints"
	leaseDuration = time.Minute
)

var (
	ErrBusy       = maintenance.ErrBusy
	ErrLost       = maintenance.ErrLost
	errDefinition = maintenance.ErrRepairDefinition
	errRun        = errors.New("maintenance datastore operation failed")
)

// Schema declares the checkpoint ledger collection owned by system.datastore.repair-runner.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:    "datastore-repair-runner",
		Order: 6,
		Collections: []datastore.CollectionSpec{
			{Name: ledgerName},
		},
	}
}

type progress struct {
	PageAfter   []byte                         `store:"pageAfter,omitempty"`
	Stage       int                            `store:"stage"`
	Cursor      int64                          `store:"cursor"`
	Checked     int64                          `store:"checked"`
	Pending     int64                          `store:"pending"`
	Changed     int64                          `store:"changed"`
	Invalid     int64                          `store:"invalid"`
	Diagnostics []maintenance.RepairDiagnostic `store:"diagnostics,omitempty"`
}

type checkpoint struct {
	ID         string    `store:"_id"`
	Version    int       `store:"version"`
	Digest     string    `store:"digest"`
	Fence      int64     `store:"fence"`
	Owner      string    `store:"owner"`
	LeaseUntil time.Time `store:"leaseUntil"`
	Status     string    `store:"status"`
	Progress   progress  `store:",inline"`
}

func (p progress) portable(r maintenance.Repair) maintenance.Checkpoint {
	return maintenance.Checkpoint{
		Owner:       r.ID,
		Version:     r.Version,
		Phase:       p.Stage,
		Cursor:      p.Cursor,
		Token:       p.PageAfter,
		Checked:     p.Checked,
		Pending:     p.Pending,
		Changed:     p.Changed,
		Invalid:     p.Invalid,
		Diagnostics: slices.Clone(p.Diagnostics),
	}
}

func resultOf(r maintenance.Repair, p progress) maintenance.RepairResult {
	state := "clean"
	switch {
	case p.Invalid > 0:
		state = "invalid"
	case p.Changed > 0:
		state = "applied"
	case p.Pending > 0:
		state = "pending"
	}
	return maintenance.RepairResult{
		ID:          r.ID,
		Version:     r.Version,
		State:       state,
		Checked:     p.Checked,
		Pending:     p.Pending,
		Changed:     p.Changed,
		Invalid:     p.Invalid,
		Diagnostics: slices.Clone(p.Diagnostics),
	}
}

func current(ctx context.Context, st datastore.Store, r maintenance.Repair) (*checkpoint, error) {
	var c checkpoint
	err := st.Collection(ledgerName).FindOne(ctx, datastore.Eq("_id", r.ID), datastore.FindOneOptions{}, &c)
	if errors.Is(err, datastore.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if c.Version < 1 || c.Version > r.Version || c.Fence < 1 || c.Fence == math.MaxInt64 || c.Owner == "" || c.LeaseUntil.IsZero() || (c.Status != "complete" && c.Status != "running") {
		return nil, errDefinition
	}
	if c.Version == r.Version && (c.Digest != r.Definition || !r.Accepts(c.Progress.portable(r))) {
		return nil, errDefinition
	}
	return &c, nil
}

func claim(ctx context.Context, st datastore.Store, r maintenance.Repair) (checkpoint, error) {
	owner := rand.Text()
	now := time.Now().UTC()
	until := now.Add(leaseDuration)
	var claimed checkpoint
	err := st.WithinTx(ctx, func(txCtx context.Context) error {
		prev, err := current(txCtx, st, r)
		if err != nil {
			return err
		}
		col := st.Collection(ledgerName)
		c := checkpoint{
			ID:         r.ID,
			Version:    r.Version,
			Digest:     r.Definition,
			Fence:      1,
			Owner:      owner,
			Status:     "running",
			LeaseUntil: until,
		}
		if prev == nil {
			if err := col.InsertOne(txCtx, c); err != nil {
				return err
			}
			claimed = c
			return nil
		}
		if prev.Status == "running" && prev.LeaseUntil.After(now) {
			return ErrBusy
		}
		c.Fence = prev.Fence + 1
		if prev.Status == "running" && prev.Version == r.Version {
			c.Progress = prev.Progress
		}
		filter := datastore.And(
			datastore.Eq("_id", r.ID),
			datastore.Eq("fence", prev.Fence),
			datastore.Eq("digest", prev.Digest),
			datastore.Eq("version", prev.Version),
			datastore.Eq("status", prev.Status),
		)
		mut := datastore.NewMutation().
			Set("owner", owner).
			Set("version", c.Version).
			Set("digest", c.Digest).
			Set("fence", c.Fence).
			Set("status", c.Status).
			Set("leaseUntil", until).
			Set("pageAfter", c.Progress.PageAfter).
			Set("stage", c.Progress.Stage).
			Set("cursor", c.Progress.Cursor).
			Set("checked", c.Progress.Checked).
			Set("pending", c.Progress.Pending).
			Set("changed", c.Progress.Changed).
			Set("invalid", c.Progress.Invalid).
			Set("diagnostics", c.Progress.Diagnostics)
		res, err := col.UpdateOne(txCtx, filter, mut, false)
		if err != nil {
			return err
		}
		if res.Matched != 1 {
			return ErrBusy
		}
		claimed = c
		return nil
	})
	if errors.Is(err, datastore.ErrDuplicateKey) {
		return checkpoint{}, ErrBusy
	}
	if err != nil {
		return checkpoint{}, err
	}
	return claimed, nil
}

func ownershipFilter(c checkpoint) datastore.Filter {
	return datastore.And(
		datastore.Eq("_id", c.ID),
		datastore.Eq("owner", c.Owner),
		datastore.Eq("fence", c.Fence),
		datastore.Eq("version", c.Version),
		datastore.Eq("digest", c.Digest),
		datastore.Eq("status", "running"),
	)
}

func page(ctx context.Context, r maintenance.Repair, apply bool, p *progress) (bool, error) {
	next, done, err := r.Step(ctx, p.portable(r), maintenance.Batch{Apply: apply, Limit: maintenance.MaxRepairBatch})
	if err == nil {
		*p = progress{
			Stage:       next.Phase,
			Cursor:      next.Cursor,
			PageAfter:   next.Token,
			Checked:     next.Checked,
			Pending:     next.Pending,
			Changed:     next.Changed,
			Invalid:     next.Invalid,
			Diagnostics: slices.Clone(next.Diagnostics),
		}
	}
	return done, err
}

func inspect(ctx context.Context, st datastore.Store, r maintenance.Repair) (progress, error) {
	var p progress
	stepCtx := st.DetachTx(ctx)
	for {
		next := p
		done, err := page(stepCtx, r, false, &next)
		if err != nil {
			return p, err
		}
		p = next
		if done {
			return p, nil
		}
	}
}

func advance(ctx context.Context, st datastore.Store, r maintenance.Repair, c *checkpoint) (bool, error) {
	now := time.Now().UTC()
	if !c.LeaseUntil.After(now) {
		return false, ErrLost
	}
	p := c.Progress
	// Execute domain step detached from repair-runner's own datastore transaction to preserve
	// single-owner transaction isolation and prevent single-file SQLite lock re-entrancy.
	end, err := page(st.DetachTx(ctx), r, true, &p)
	if err != nil {
		return false, err
	}
	nextNow := time.Now().UTC()
	nextLease := nextNow.Add(leaseDuration)
	status := "running"
	if end {
		status = "complete"
		nextLease = nextNow
	}
	err = st.WithinTx(ctx, func(txCtx context.Context) error {
		guard := datastore.And(
			ownershipFilter(*c),
			datastore.Eq("stage", c.Progress.Stage),
			datastore.Eq("cursor", c.Progress.Cursor),
		)
		mut := datastore.NewMutation().
			Set("pageAfter", p.PageAfter).
			Set("stage", p.Stage).
			Set("cursor", p.Cursor).
			Set("checked", p.Checked).
			Set("pending", p.Pending).
			Set("changed", p.Changed).
			Set("invalid", p.Invalid).
			Set("diagnostics", p.Diagnostics).
			Set("leaseUntil", nextLease).
			Set("status", status)
		res, err := st.Collection(ledgerName).UpdateOne(txCtx, guard, mut, false)
		if err != nil {
			return err
		}
		if res.Matched != 1 {
			return ErrLost
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	c.Progress = p
	c.LeaseUntil = nextLease
	c.Status = status
	return end, nil
}

func release(ctx context.Context, st datastore.Store, c checkpoint) {
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	// Best-effort lease release on abort so another operator can re-claim without waiting for lease expiry.
	_, _ = st.Collection(ledgerName).UpdateOne(cleanup, ownershipFilter(c), datastore.NewMutation().Set("leaseUntil", time.Now().UTC()), false)
}

func applyRepair(ctx context.Context, st datastore.Store, r maintenance.Repair) (progress, error) {
	prior, err := current(ctx, st, r)
	if err != nil {
		return progress{}, err
	}
	if prior != nil && prior.Status == "complete" && prior.Version == r.Version {
		p, err := inspect(ctx, st, r)
		if err != nil {
			return p, err
		}
		if p.Invalid == prior.Progress.Invalid && p.Pending == 0 {
			return p, nil
		}
	}
	c, err := claim(ctx, st, r)
	if err != nil {
		return progress{}, err
	}
	finished := false
	defer func() {
		if !finished {
			release(ctx, st, c)
		}
	}()
	for {
		end, err := advance(ctx, st, r, &c)
		if errors.Is(err, datastore.ErrDuplicateKey) || errors.Is(err, datastore.ErrSequenceRace) {
			end, err = advance(ctx, st, r, &c)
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

// Runner implements maintenance.RepairRunner over an engine-agnostic datastore.Store.
type Runner struct {
	Store datastore.Store
}

func (r Runner) RunRepairs(ctx context.Context, mode string, actions []maintenance.Repair) ([]maintenance.RepairResult, error) {
	if r.Store == nil || (mode != "plan" && mode != "apply" && mode != "verify") {
		return nil, errDefinition
	}
	seen := make(map[string]bool, len(actions))
	for _, act := range actions {
		if !act.Valid() || seen[act.ID] {
			return nil, errDefinition
		}
		seen[act.ID] = true
	}
	results := make([]maintenance.RepairResult, 0, len(actions))
	for _, act := range actions {
		var p progress
		var err error
		if mode == "apply" {
			p, err = applyRepair(ctx, r.Store, act)
		} else {
			p, err = inspect(ctx, r.Store, act)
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
		results = append(results, resultOf(act, p))
	}
	return results, nil
}
