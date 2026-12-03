//go:build !dokidoki_independent_store

package accounts

import (
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	native "github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/mongo/maintenance"
)

type RepairSink interface{ AddRepair(port.Repair) error }
type RepairInputs struct {
	Native native.RepairBuilder
	Out    RepairSink
}

func RegisterRepair(in RepairInputs) error {
	action, err := native.Repair(in.Native)
	if err != nil {
		return err
	}
	return in.Out.AddRepair(action)
}
