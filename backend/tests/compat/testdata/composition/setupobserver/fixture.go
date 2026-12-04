package database

import (
	"context"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/composition/state"
)

func (s *Setups) ObserveSetup(owner string, item Preparation) error {
	ensure := item.Ensure
	item.Ensure = func(ctx context.Context, db Connection) error {
		if err := ensure(ctx, db); err != nil {
			return err
		}
		state.Setups = append(state.Setups, state.Setup{Owner: owner, ID: item.ID, Order: item.Order, Suborder: item.Suborder})
		return nil
	}
	return s.AddSetup(item)
}
