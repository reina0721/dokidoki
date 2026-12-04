package mongo

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/composition/state"
)

func (s *Setups) ObserveSetup(owner string, item dbconn.Preparation) error {
	ensure := item.Ensure
	item.Ensure = func(ctx context.Context, db dbconn.Connection) error {
		if err := ensure(ctx, db); err != nil {
			return err
		}
		state.Setups = append(state.Setups, state.Setup{Owner: owner, ID: item.ID, Order: item.Order, Suborder: item.Suborder})
		return nil
	}
	return s.AddSetup(item)
}
