package challenge

import (
	"context"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store/statement"
)

type Challenges struct {
	Statements *statement.Ledger
	Waiter     clock.Waiter
	Store      datastore.Store
	Tx         transaction.Transactor
}

func (s *Challenges) withinTx(ctx context.Context, fn func(context.Context) error) error {
	if s.Tx != nil {
		return s.Tx.Within(ctx, fn)
	}
	return s.Store.WithinTx(ctx, fn)
}

func (s *Challenges) challenges(bound bool) (datastore.Collection, string) {
	if bound {
		return s.Store.Collection("general-2fa-email-verification-codes"), "uuid"
	}
	return s.Store.Collection("general-email-verification-codes"), "emailLowerCase"
}

func localDayStart(now time.Time) int64 {
	y, m, d := now.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, now.Location()).UnixMilli()
}

var challengeProofFields = []string{
	"_id",
	"verificationCode",
	"verificationCreatedDate",
	"lastVerifierAttemptDate",
	"totalCreateTimesToday",
	"totalVerifierTimesToday",
	"used",
}

func (s *Challenges) ClaimEmail(ctx context.Context, bound bool, owner, purpose string, now time.Time, max int, ttl time.Duration) (store.EmailChallenge, error) {
	col, key := s.challenges(bound)
	where := datastore.And(
		datastore.Eq(key, owner),
		datastore.Eq("exclusive", purpose),
		datastore.Eq("used", false),
		datastore.Gte("verificationCreatedDate", now.Add(-ttl).UnixMilli()),
	)
	dayStart := localDayStart(now)
	nowMs := now.UnixMilli()

	var result store.EmailChallenge
	err := s.withinTx(ctx, func(tx context.Context) error {
		var raw datastore.Document
		// Return only the existing proof DTO. The match excludes used or expired
		// material before the store returns any code or legacy document fields.
		if err := col.FindOne(tx, where, datastore.FindOneOptions{Projection: challengeProofFields}, &raw); err != nil {
			return err
		}
		if codeVal, exists := raw["verificationCode"]; exists && codeVal != nil {
			if _, ok := codeVal.(string); !ok {
				return errors.New("malformed verification challenge code type")
			}
		}
		var current store.EmailChallenge
		if err := datastore.DecodeDoc(raw, &current); err != nil {
			return err
		}
		refTime := current.Created
		if current.LastAttempt != nil {
			refTime = *current.LastAttempt
		}
		count := current.Attempts
		if refTime < dayStart {
			count = 0
		}
		if count >= max {
			return datastore.ErrNotFound
		}
		return col.FindOneAndUpdate(
			tx,
			datastore.And(where, datastore.Eq("_id", current.ID)),
			datastore.NewMutation().Set("totalVerifierTimesToday", count+1).Set("lastVerifierAttemptDate", nowMs),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true, Projection: challengeProofFields},
			&result,
		)
	})
	return result, err
}
