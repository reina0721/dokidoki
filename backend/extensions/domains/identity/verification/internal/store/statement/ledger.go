// Package statement stores the facts a synchronous verification mail sender
// can prove. It has no connection to SMTP or to a challenge collection.
package statement

import (
	"context"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
)

const Collection = "verification-delivery-statements"

var (
	errUnavailable = errors.New("verification delivery statements unavailable")
	errInvalid     = errors.New("invalid verification delivery statement")
	errConflict    = errors.New("verification delivery statement no longer matches")
)

type Ledger struct{ store datastore.Store }

func New(st datastore.Store) *Ledger { return &Ledger{store: st} }

func (l *Ledger) activeStore() (datastore.Store, error) {
	if l == nil || l.store == nil {
		return nil, errUnavailable
	}
	return l.store, nil
}

// Reserve participates in the exact transaction and store which wrote the code.
// No caller-supplied purpose, owner or mail data enters the statement.
func (l *Ledger) Reserve(ctx context.Context, challengeStore datastore.Store, id string, bound bool, at time.Time) error {
	st, err := l.activeStore()
	if err != nil {
		return err
	}
	if !store.ValidID(id) {
		return errInvalid
	}
	if challengeStore == nil || st.Owner() != challengeStore.Owner() || st.StoreID() != challengeStore.StoreID() {
		return errUnavailable
	}
	_, active, txErr := transaction.HandleFrom(ctx, st.Owner())
	if txErr != nil || !active {
		return errUnavailable
	}
	kind := "general"
	if bound {
		kind = "factor"
	}
	return st.Collection(Collection).InsertOne(ctx, datastore.Document{
		"_id":         id,
		"kind":        kind,
		"reservedAt":  at.UTC().Truncate(time.Millisecond),
		"outcome":     "reserved",
		"restoration": "pending",
		"revision":    int64(1),
		"open":        true,
	})
}

func (l *Ledger) Accepted(ctx context.Context, id string, outcome string) error {
	if outcome != "accepted" {
		return errInvalid
	}
	return l.record(ctx, id, outcome, "none", false)
}

func (l *Ledger) Rejected(ctx context.Context, id string, outcome string, matched bool, restoreErr error) error {
	switch outcome {
	case "pre_send", "rejected", "unknown":
	default:
		return errInvalid
	}
	restoration := "superseded"
	if restoreErr != nil {
		restoration = "failed"
	} else if matched {
		restoration = "restored"
	}
	return l.record(ctx, id, outcome, restoration, outcome == "unknown" || restoration == "failed")
}

func (l *Ledger) record(ctx context.Context, id string, outcome, restoration string, open bool) error {
	st, err := l.activeStore()
	if err != nil {
		return err
	}
	if !store.ValidID(id) {
		return errInvalid
	}
	c := st.Collection(Collection)
	opCtx := st.DetachTx(ctx)
	from := []datastore.Filter{datastore.Eq("outcome", "reserved")}
	// A caller which retains the original in-memory CAS can report a later
	// confirmed repair. A repeated result must not reopen an acknowledged row.
	if restoration == "restored" || restoration == "superseded" {
		from = append(from, datastore.And(datastore.Eq("outcome", outcome), datastore.Eq("restoration", "failed")))
	}
	mut := datastore.NewMutation().
		Set("outcome", outcome).
		Set("restoration", restoration).
		Set("open", open).
		Inc("revision", int64(1)).
		CurrentTime("recordedAt", time.Now().UTC())
	result, err := c.UpdateOne(opCtx, datastore.And(datastore.Eq("_id", id), datastore.Or(from...)), mut, false)
	if err != nil || result.Matched == 1 {
		return err
	}
	n, err := c.Count(opCtx, datastore.And(datastore.Eq("_id", id), datastore.Eq("outcome", outcome), datastore.Eq("restoration", restoration)))
	if err != nil || n == 1 {
		return err
	}
	return errConflict
}
