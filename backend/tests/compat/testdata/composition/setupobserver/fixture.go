package mongo

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/system/mongo/api"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/composition/state"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func (s *Setups) ObserveSetup(owner string, item api.Setup) error {
	ensure := item.Ensure
	item.Ensure = func(ctx context.Context, db *mongo.Database) error {
		if err := ensure(ctx, db); err != nil {
			return err
		}
		state.Setups = append(state.Setups, state.Setup{Owner: owner, ID: item.ID, Order: item.Order, Suborder: item.Suborder})
		return nil
	}
	return s.AddSetup(item)
}
