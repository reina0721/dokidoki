package challenge

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
)

func (s *Challenges) ConsumeEmail(ctx context.Context, bound bool, challenge store.EmailChallenge) error {
	col, _ := s.challenges(bound)
	where := datastore.And(
		datastore.Eq("_id", challenge.ID),
		datastore.Eq("used", false),
		datastore.Eq("verificationCode", challenge.Code),
		datastore.Eq("verificationCreatedDate", challenge.Created),
	)
	// Keep the generation timestamp unique across accounts. A consumed challenge
	// has no remaining resend cooldown, as indicated by its used flag.
	update := datastore.NewMutation().
		Set("used", true).
		Set("totalCreateTimesToday", 0).
		Set("totalVerifierTimesToday", 0)
	result, err := col.UpdateOne(ctx, where, update, false)
	return store.Matched(result, err)
}
