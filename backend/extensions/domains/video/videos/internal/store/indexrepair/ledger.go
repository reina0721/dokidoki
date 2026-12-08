// Package indexrepair stores video-owned reconciliation state. It never calls Elasticsearch.
package indexrepair

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
)

const (
	// WorkCollection also supplies tombstones for the inventory reconciliation.
	WorkCollection  = "video-index-repairs"
	fenceCollection = "video-index-fences"
	maxID           = int64(1<<53 - 1)
	maxCASRetries   = 64
)

var (
	errUnavailable = errors.New("video index repair store unavailable")
	errID          = errors.New("invalid video index repair identity")
	errFence       = errors.New("video index fence requires the active video transaction")
)

type Settings struct {
	Hold, Lease, Backoff, MaxBackoff time.Duration
	MaxAttempts                      int
}

func Defaults() Settings {
	return Settings{Hold: 30 * time.Second, Lease: 30 * time.Second, Backoff: time.Second, MaxBackoff: time.Minute, MaxAttempts: 8}
}

type Ledger struct {
	source datastore.Store
	cfg    Settings
}

func New(st datastore.Store, cfg Settings) *Ledger {
	def := Defaults()
	if cfg.Hold == 0 {
		cfg.Hold = def.Hold
	}
	if cfg.Lease == 0 {
		cfg.Lease = def.Lease
	}
	if cfg.Backoff == 0 {
		cfg.Backoff = def.Backoff
	}
	if cfg.MaxBackoff == 0 {
		cfg.MaxBackoff = def.MaxBackoff
	}
	if cfg.MaxAttempts == 0 {
		cfg.MaxAttempts = def.MaxAttempts
	}
	return &Ledger{source: st, cfg: cfg}
}

func (l *Ledger) LeaseDuration() time.Duration { return l.cfg.Lease }

func (l *Ledger) requireStore() (datastore.Store, error) {
	if l == nil || l.source == nil {
		return nil, errUnavailable
	}
	return l.source, nil
}

func validID(id int64) bool { return id > 0 && id <= maxID }

func eqOrZeroInt(field string, val int) datastore.Filter {
	if val == 0 {
		return datastore.Or(datastore.Exists(field, false), datastore.Eq(field, 0))
	}
	return datastore.Eq(field, val)
}

func eqOrEmptyStr(field string, val string) datastore.Filter {
	if val == "" {
		return datastore.Or(datastore.Exists(field, false), datastore.Eq(field, ""))
	}
	return datastore.Eq(field, val)
}

// independent preserves caller deadlines/cancellation while detaching any active
// transaction handle so repair-ledger operations settle independently.
func (l *Ledger) independent(ctx context.Context) context.Context {
	if l == nil || l.source == nil {
		return ctx
	}
	return l.source.DetachTx(ctx)
}

func (l *Ledger) PrepareStorage(ctx context.Context) error {
	st, err := l.requireStore()
	if err != nil {
		return err
	}
	opCtx := l.independent(ctx)
	if err := st.Ping(opCtx); err != nil {
		return err
	}
	for _, name := range []string{WorkCollection, fenceCollection} {
		if _, err := st.Inspect(opCtx, name); err != nil {
			return err
		}
	}
	return nil
}

// Prepare verifies durable storage availability for the repair worker.
func (l *Ledger) Prepare(ctx context.Context) error {
	return l.PrepareStorage(ctx)
}

// Fence is the sole method that must participate in the caller's transaction.
// The separate collection prevents the intent write from waiting on this fence.
func (l *Ledger) Fence(ctx context.Context, id int64) error {
	if !validID(id) {
		return errID
	}
	st, err := l.requireStore()
	if err != nil {
		return err
	}
	_, hasTx, txErr := transaction.HandleFrom(ctx, st.Owner())
	if txErr != nil || !hasTx {
		return errFence
	}
	_, err = st.Collection(fenceCollection).UpdateOne(
		ctx,
		datastore.Eq("_id", id),
		datastore.NewMutation().Inc("revision", int64(1)),
		true,
	)
	return err
}

type record struct {
	ID           int64      `store:"_id"`
	Generation   int64      `store:"generation"`
	State        string     `store:"state"`
	Attempts     int        `store:"attempts"`
	Token        string     `store:"token"`
	Reason       string     `store:"reason"`
	Dirty        bool       `store:"dirty"`
	DueAt        *time.Time `store:"dueAt"`
	WaitingSince *time.Time `store:"waitingSince,omitempty"`
	FinishedAt   *time.Time `store:"finishedAt,omitempty"`
}

func (l *Ledger) queue(ctx context.Context, id int64, changeAll bool, changeStates []string, delay time.Duration, late bool) (record, error) {
	if !validID(id) {
		return record{}, errID
	}
	st, err := l.requireStore()
	if err != nil {
		return record{}, err
	}
	opCtx := l.independent(ctx)
	coll := st.Collection(WorkCollection)

	for attempt := 0; attempt < maxCASRetries; attempt++ {
		var cur record
		err := coll.FindOne(opCtx, datastore.Eq("_id", id), datastore.FindOneOptions{}, &cur)
		if errors.Is(err, datastore.ErrNotFound) {
			if !changeAll && !slices.Contains(changeStates, "missing") {
				return record{}, nil
			}
			now := time.Now().UTC()
			dueAt := now.Add(delay)
			doc := record{
				ID:           id,
				Generation:   1,
				State:        "waiting",
				Attempts:     0,
				Token:        "",
				Reason:       "",
				Dirty:        late,
				DueAt:        &dueAt,
				WaitingSince: &now,
			}
			iErr := coll.InsertOne(opCtx, doc)
			if errors.Is(iErr, datastore.ErrDuplicateKey) {
				continue
			}
			return doc, iErr
		}
		if err != nil {
			return record{}, err
		}

		shouldChange := changeAll || slices.Contains(changeStates, cur.State)
		if !shouldChange {
			if late && cur.State == "waiting" && !cur.Dirty {
				var updated record
				uErr := coll.FindOneAndUpdate(
					opCtx,
					datastore.And(
						datastore.Eq("_id", id),
						datastore.Eq("generation", cur.Generation),
						datastore.Eq("state", cur.State),
					),
					datastore.NewMutation().Set("dirty", true),
					datastore.FindOneAndUpdateOptions{ReturnAfter: true},
					&updated,
				)
				if errors.Is(uErr, datastore.ErrNotFound) {
					continue
				}
				return updated, uErr
			}
			return cur, nil
		}

		nextAttempts := 0
		if late && cur.State == "running" {
			nextAttempts = cur.Attempts
		}
		now := time.Now().UTC()
		dueAt := now.Add(delay)
		var updated record
		uErr := coll.FindOneAndUpdate(
			opCtx,
			datastore.And(
				datastore.Eq("_id", id),
				datastore.Eq("generation", cur.Generation),
				datastore.Eq("state", cur.State),
				eqOrZeroInt("attempts", cur.Attempts),
				eqOrEmptyStr("token", cur.Token),
			),
			datastore.NewMutation().
				Set("generation", cur.Generation+1).
				Set("state", "waiting").
				Set("attempts", nextAttempts).
				Set("token", "").
				Set("reason", "").
				Set("dueAt", dueAt).
				Set("waitingSince", now).
				Set("dirty", late),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		)
		if errors.Is(uErr, datastore.ErrNotFound) {
			continue
		}
		return updated, uErr
	}
	return record{}, errors.New("video index repair queue contention limit exceeded")
}

func (l *Ledger) Intent(ctx context.Context, id int64) (int64, error) {
	r, err := l.queue(ctx, id, true, nil, l.cfg.Hold, false)
	return r.Generation, err
}

func (l *Ledger) Enroll(ctx context.Context, id int64) error {
	_, err := l.queue(ctx, id, false, []string{"missing", "clean"}, 0, false)
	return err
}

func (l *Ledger) Recheck(ctx context.Context, id int64) error {
	_, err := l.queue(ctx, id, false, []string{"missing", "running", "clean"}, l.cfg.Hold, true)
	return err
}

func (l *Ledger) transition(ctx context.Context, filter datastore.Filter, mutation datastore.Mutation) (bool, error) {
	st, err := l.requireStore()
	if err != nil {
		return false, err
	}
	res, err := st.Collection(WorkCollection).UpdateOne(l.independent(ctx), filter, mutation, false)
	return err == nil && res.Matched == 1, err
}

func cleanMutation(now time.Time) datastore.Mutation {
	return datastore.NewMutation().
		Set("state", "clean").
		Set("reason", "").
		Set("token", "").
		Set("dueAt", nil).
		Set("dirty", false).
		Set("finishedAt", now)
}

func (l *Ledger) Confirm(ctx context.Context, id, generation int64) (bool, error) {
	if !validID(id) || generation < 1 {
		return false, errID
	}
	return l.transition(
		ctx,
		datastore.And(
			datastore.Eq("_id", id),
			datastore.Eq("generation", generation),
			datastore.Eq("state", "waiting"),
			datastore.Ne("dirty", true),
		),
		cleanMutation(time.Now().UTC()),
	)
}

func (l *Ledger) Replay(ctx context.Context, id int64) (bool, error) {
	if !validID(id) {
		return false, errID
	}
	now := time.Now().UTC()
	return l.transition(
		ctx,
		datastore.And(datastore.Eq("_id", id), datastore.Eq("state", "manual")),
		datastore.NewMutation().
			Set("state", "waiting").
			Inc("generation", int64(1)).
			Set("reason", "").
			Set("attempts", 0).
			Set("dueAt", now).
			Set("waitingSince", now).
			Set("token", ""),
	)
}
