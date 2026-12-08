package challenge

import (
	"context"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
)

// ReserveEmail rechecks the application quota inside each transaction attempt.
// A committed reservation returns a restoration function matching that exact
// generation and attempt count. A quota rejection returns no restoration.
func (s *Challenges) ReserveEmail(ctx context.Context, in store.EmailReservationInput, now func() time.Time,
	counts func(store.EmailChallenge, time.Time) (int, int, bool)) (func(context.Context) error, error) {
	result, err := s.reserve(ctx, in, now, counts, "")
	if err != nil || result == nil {
		return nil, err
	}
	return func(ctx context.Context) error { _, err := result.Restore(ctx); return err }, nil
}

// ReserveDelivery can return a sendable receipt only after its transaction
// commits. Joining an enclosing transaction would allow SMTP before commit.
func (s *Challenges) ReserveDelivery(ctx context.Context, in store.EmailReservationInput, now func() time.Time,
	counts func(store.EmailChallenge, time.Time) (int, int, bool)) (*store.DeliveryReservation, error) {
	if s == nil || s.Statements == nil || s.Store == nil {
		return nil, errors.New("verification delivery storage unavailable")
	}
	return s.reserve(ctx, in, now, counts, datastore.NewID())
}

func (s *Challenges) reserve(ctx context.Context, in store.EmailReservationInput, now func() time.Time,
	counts func(store.EmailChallenge, time.Time) (int, int, bool), id string) (*store.DeliveryReservation, error) {
	// Both send paths require their own durable commit before contacting the mailer.
	if transaction.OwnerFrom(ctx) != "" {
		return nil, errors.New("verification mail requires a committed reservation")
	}
	col, key := s.challenges(in.Bound)
	for range 4 {
		var receipt *store.DeliveryReservation
		err := s.withinTx(ctx, func(tx context.Context) error {
			receipt = nil
			current := now()
			var previous store.EmailChallenge
			var prevDoc datastore.Document
			err := col.FindOne(tx, datastore.Eq(key, in.Owner), datastore.FindOneOptions{}, &prevDoc)
			switch {
			case err == nil:
				if err := datastore.DecodeDoc(prevDoc, &previous); err != nil {
					return err
				}
				prevDoc = datastore.CloneDoc(prevDoc)
			case errors.Is(err, datastore.ErrNotFound):
				prevDoc = nil
			default:
				return err
			}
			sends, attempts, allowed := counts(previous, current)
			if !allowed {
				return nil
			}
			generation := current.UnixMilli()
			fields := datastore.Document{
				key:                       in.Owner,
				"exclusive":               in.Purpose,
				"verificationCode":        in.Code,
				"verificationCreatedDate": generation,
				"totalCreateTimesToday":   sends + 1,
				"totalVerifierTimesToday": attempts,
				"lastVerifierAttemptDate": generation,
				"used":                    false,
				"createdDateTime":         generation,
				"editedDateTime":          generation,
			}
			if !in.Bound {
				fields["email"] = in.Email
			}
			if in.Actor != "" {
				fields["createdBy"] = in.Actor
				fields["editedBy"] = in.Actor
			}
			if id != "" {
				fields["deliveryGeneration"] = id
			}
			if prevDoc == nil {
				fields["_id"] = datastore.NewID()
				err = col.InsertOne(tx, fields)
			} else {
				mut := datastore.NewMutation()
				for k, v := range fields {
					mut = mut.Set(k, v)
				}
				if id == "" {
					if _, hasGen := prevDoc["deliveryGeneration"]; hasGen {
						mut = mut.Unset("deliveryGeneration")
					}
				}
				err = store.Matched(col.UpdateOne(tx, datastore.Eq("_id", previous.ID), mut, false))
			}
			if err != nil {
				return err
			}
			matchConds := []datastore.Filter{
				datastore.Eq(key, in.Owner),
				datastore.Eq("verificationCreatedDate", generation),
				datastore.Eq("verificationCode", in.Code),
				datastore.Eq("used", false),
				datastore.Eq("totalVerifierTimesToday", attempts),
			}
			receipt = &store.DeliveryReservation{}
			if id != "" {
				if err := s.Statements.Reserve(tx, s.Store, id, in.Bound, current); err != nil {
					return err
				}
				matchConds = append(matchConds, datastore.Eq("deliveryGeneration", id))
				receipt.ID = id
				receipt.Finish = func(ctx context.Context, outcome string) error { return s.Statements.Accepted(ctx, id, outcome) }
				receipt.Resolve = func(ctx context.Context, outcome string, matched bool, restoreErr error) error {
					return s.Statements.Rejected(ctx, id, outcome, matched, restoreErr)
				}
			}
			receipt.Restore = restoreGeneration(col, datastore.And(matchConds...), prevDoc)
			if id != "" {
				receipt.Restore = settleOnce(receipt.Restore)
			}
			return nil
		})
		if err == nil {
			return receipt, nil
		}
		if !store.MatchError(err, func(e error) bool { return errors.Is(e, datastore.ErrDuplicateKey) }) {
			return nil, err
		}
		if err := clock.Wait(ctx, s.Waiter, time.Millisecond); err != nil {
			return nil, err
		}
	}
	return nil, errors.New("verification code reservation exhausted")
}
