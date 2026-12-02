package router

import (
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/composition/state"
)

func (r *Routes) ObserveRoute(owner string, op transport.Route) error {
	if err := r.AddOwnedRoute(owner, op); err != nil {
		return err
	}
	state.Routes = append(state.Routes, state.Route{Owner: owner, OperationOwner: op.OperationOwner, Name: op.OperationName, Key: op.Method + " " + op.Path, ID: op.ID})
	return nil
}
