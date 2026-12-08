package challenge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store/statement"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type transactionFunc func(context.Context, func(context.Context) error) error

func (f transactionFunc) Within(ctx context.Context, run func(context.Context) error) error {
	return f(ctx, run)
}

func allow(previous store.EmailChallenge, _ time.Time) (int, int, bool) {
	return previous.Sends, previous.Attempts, true
}

func count(t *testing.T, col datastore.Collection, where datastore.Filter, want int64) {
	t.Helper()
	n, err := col.Count(t.Context(), where)
	if err != nil || n != want {
		t.Fatal("unexpected durable document count", n, want, err)
	}
}

func TestReliableReservationAndStatementCommitOrAbortTogether(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.verification", store.Schema())
	ledger := statement.New(ds)
	if err := ledger.Prepare(ctx); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	wall := func() time.Time { return now }
	for _, bound := range []bool{false, true} {
		in := store.EmailReservationInput{Bound: bound, Owner: "private-owner", Email: "private@example.test", Purpose: "private-purpose", Actor: "private-actor", Code: "003781"}
		ch := &Challenges{Store: ds, Statements: ledger}
		c, _ := ch.challenges(bound)
		stmts := ds.Collection(statement.Collection)
		kind := "general"
		if bound {
			kind = "factor"
		}
		failed := errors.New("injected transaction abort")
		ch.Tx = transactionFunc(func(ctx context.Context, run func(context.Context) error) error {
			return ds.WithinTx(ctx, func(tx context.Context) error {
				if err := run(tx); err != nil {
					return err
				}
				// Independent reads cannot see an uncommitted code or receipt.
				count(t, c, datastore.All(), 0)
				count(t, stmts, datastore.Eq("kind", kind), 0)
				return failed
			})
		})
		receipt, err := ch.ReserveDelivery(ctx, in, wall, allow)
		if receipt != nil || !errors.Is(err, failed) {
			t.Fatal("transaction abort allowed delivery")
		}
		count(t, c, datastore.All(), 0)
		count(t, stmts, datastore.Eq("kind", kind), 0)
		ch.Tx = nil
		receipt, err = ch.ReserveDelivery(ctx, in, wall, func(store.EmailChallenge, time.Time) (int, int, bool) { return 0, 0, false })
		if err != nil || receipt != nil {
			t.Fatal("quota rejection changed", err)
		}
		count(t, c, datastore.All(), 0)
		count(t, stmts, datastore.Eq("kind", kind), 0)
		if err = ds.WithinTx(ctx, func(tx context.Context) error {
			r, e := ch.ReserveDelivery(tx, in, wall, allow)
			if e == nil || r != nil {
				t.Fatal("sent inside outer transaction")
			}
			restore, e := ch.ReserveEmail(tx, in, wall, allow)
			if e == nil || restore != nil {
				t.Fatal("legacy sender obtained an uncommitted reservation")
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		ch.Tx = transactionFunc(func(ctx context.Context, run func(context.Context) error) error {
			if err := ds.WithinTx(ctx, func(tx context.Context) error {
				if err := run(tx); err != nil {
					return err
				}
				return failed
			}); !errors.Is(err, failed) {
				return errors.New("first attempt did not abort")
			}
			return ds.WithinTx(ctx, run)
		})
		receipt, err = ch.ReserveDelivery(ctx, in, wall, allow)
		if err != nil || receipt == nil {
			t.Fatal("committed retry did not produce a receipt", err)
		}
		count(t, c, datastore.All(), 1)
		count(t, stmts, datastore.Eq("kind", kind), 1)
		var raw datastore.Document
		if err := stmts.FindOne(ctx, datastore.And(datastore.Eq("_id", receipt.ID), datastore.Eq("kind", kind), datastore.Eq("outcome", "reserved")), datastore.FindOneOptions{}, &raw); err != nil {
			t.Fatal(err)
		}
		if len(raw) != 7 {
			t.Fatalf("unexpected reservation fact fields: %d %+v", len(raw), raw)
		}
		encoded, _ := json.Marshal(raw)
		for _, private := range []string{in.Email, in.Owner, in.Purpose, in.Code, in.Actor, "verificationCode", "emailLowerCase"} {
			if bytes.Contains(encoded, []byte(private)) {
				t.Fatal("private challenge material reached the ledger")
			}
		}
		if err = receipt.Finish(ctx, "accepted"); err != nil {
			t.Fatal(err)
		}
		count(t, stmts, datastore.And(
			datastore.Eq("_id", receipt.ID),
			datastore.Eq("outcome", "accepted"),
			datastore.Eq("restoration", "none"),
			datastore.Eq("open", false),
		), 1)
	}
}

func TestReceiptRestoreProtectsGenerationProofAttemptsAndLegacyDocument(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.verification", store.Schema())
	l := statement.New(ds)
	if err := l.Prepare(ctx); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	ch := Challenges{Store: ds, Statements: l}
	c, _ := ch.challenges(false)
	input := store.EmailReservationInput{Owner: "history@example.test", Email: "history@example.test", Code: "001010", Purpose: "login"}
	beforeID := datastore.NewID()
	if err := c.InsertOne(ctx, datastore.Document{
		"_id":                     beforeID,
		"emailLowerCase":          input.Owner,
		"email":                   input.Email,
		"verificationCreatedDate": now.Add(-time.Hour).UnixMilli(),
		"extraLegacyField":        "old-private-data",
	}); err != nil {
		t.Fatal(err)
	}
	var prevDoc datastore.Document
	if err := c.FindOne(ctx, datastore.Eq("_id", beforeID), datastore.FindOneOptions{}, &prevDoc); err != nil {
		t.Fatal(err)
	}
	prevBytes, err := datastore.MarshalCanonicalJSON(prevDoc)
	if err != nil {
		t.Fatal(err)
	}
	wall := func() time.Time { return now }
	reserve := func() *store.DeliveryReservation {
		t.Helper()
		r, err := ch.ReserveDelivery(ctx, input, wall, allow)
		if err != nil || r == nil {
			t.Fatal("reservation failed", err)
		}
		return r
	}
	// A transient write error permits the live request to retry the same CAS.
	baseline := reserve()
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	if ok, e := baseline.Restore(stopped); ok || e == nil {
		t.Fatal("canceled restore reported success")
	}
	if ok, e := baseline.Restore(ctx); !ok || e != nil {
		t.Fatal("could not retry the same CAS", e)
	}
	var curDoc datastore.Document
	if err := c.FindOne(ctx, datastore.Eq("_id", beforeID), datastore.FindOneOptions{}, &curDoc); err != nil {
		t.Fatal(err)
	}
	curBytes, err := datastore.MarshalCanonicalJSON(curDoc)
	if err != nil || !bytes.Equal(curBytes, prevBytes) {
		t.Fatalf("changed legacy before-image:\nwant: %s\ngot:  %s", prevBytes, curBytes)
	}
	// Same clock, same generated code and same attempt counter:
	// only the receipt generation distinguishes the two reliable reservations.
	old, next := reserve(), reserve()
	matched, err := old.Restore(ctx)
	if matched || err != nil {
		t.Fatal("old receipt restored newer generation", err)
	}
	if err = old.Resolve(ctx, "unknown", matched, nil); err != nil {
		t.Fatal(err)
	}
	count(t, c, datastore.And(datastore.Eq("deliveryGeneration", next.ID), datastore.Eq("verificationCode", input.Code)), 1)
	matched, err = next.Restore(ctx)
	if !matched || err != nil {
		t.Fatal("current receipt did not restore", err)
	}
	matched, err = old.Restore(ctx)
	if matched || err != nil {
		t.Fatal("repeated a settled CAS against the returned old generation", err)
	}
	r := reserve()
	challenge, err := ch.ClaimEmail(ctx, false, input.Owner, input.Purpose, now, 5, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	matched, err = r.Restore(ctx)
	if matched || err != nil {
		t.Fatal("reverted proof attempt", err)
	}
	if err = ch.ConsumeEmail(ctx, false, challenge); err != nil {
		t.Fatal(err)
	}
	matched, err = r.Restore(ctx)
	if matched || err != nil {
		t.Fatal("revived used challenge", err)
	}
	count(t, c, datastore.And(datastore.Eq("used", true), datastore.Eq("totalVerifierTimesToday", 0)), 1)
	r = reserve()
	fallback, err := ch.ReserveEmail(ctx, input, wall, allow)
	if err != nil || fallback == nil {
		t.Fatal("compatibility path failed", err)
	}
	matched, err = r.Restore(ctx)
	if err != nil || matched {
		t.Fatal("reverted compatibility sender's generation", err)
	}
	count(t, c, datastore.Exists("deliveryGeneration", false), 1)
	if err = fallback(ctx); err != nil {
		t.Fatal(err)
	}
	count(t, ds.Collection(statement.Collection), datastore.All(), 5)
}
