package challenge

import (
	"context"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// ReserveEmail rechecks the application quota inside each transaction attempt.
// A committed reservation returns a restoration function matching that exact
// generation and attempt count. A quota rejection returns no restoration.
func (s *Challenges) ReserveEmail(ctx context.Context, in store.EmailReservationInput, now func() time.Time,
	counts func(store.EmailChallenge, time.Time) (int, int, bool)) (func(context.Context) error, error) {
	col, key := s.challenges(in.Bound)
	for range 4 {
		var restore func(context.Context) error
		err := s.Tx.Within(ctx, func(tx context.Context) error {
			restore = nil
			current := now()
			var previous store.EmailChallenge
			raw, err := col.FindOne(tx, bson.M{key: in.Owner}).Raw()
			switch {
			case err == nil:
				if err := bson.Unmarshal(raw, &previous); err != nil {
					return err
				}
			case errors.Is(err, mongo.ErrNoDocuments):
				raw = nil
			default:
				return err
			}
			sends, attempts, allowed := counts(previous, current)
			if !allowed {
				return nil
			}
			generation := current.UnixMilli()
			fields := bson.M{key: in.Owner, "exclusive": in.Purpose, "verificationCode": in.Code, "verificationCreatedDate": generation,
				"totalCreateTimesToday": sends + 1, "totalVerifierTimesToday": attempts, "lastVerifierAttemptDate": generation, "used": false,
				"createdDateTime": generation, "editedDateTime": generation}
			if !in.Bound {
				fields["email"] = in.Email
			}
			if in.Actor != "" {
				fields["createdBy"], fields["editedBy"] = in.Actor, in.Actor
			}
			if raw == nil {
				_, err = col.InsertOne(tx, fields)
			} else {
				err = store.Matched(col.UpdateOne(tx, bson.M{"_id": previous.ID}, bson.M{"$set": fields}))
			}
			if err != nil {
				return err
			}
			match := bson.M{key: in.Owner, "verificationCreatedDate": generation, "verificationCode": in.Code, "used": false, "totalVerifierTimesToday": attempts}
			restore = restoreGeneration(col, match, raw)
			return nil
		})
		if err == nil {
			return restore, nil
		}
		if !mongo.IsDuplicateKeyError(err) {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Millisecond):
		}
	}
	return nil, errors.New("无法保留验证码")
}
