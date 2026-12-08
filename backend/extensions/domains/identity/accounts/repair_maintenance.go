package accounts

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	storage "github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/maintenance"
)

type RepairSink interface{ AddRepair(port.Repair) error }
type RepairInputs struct {
	Store datastore.Store
	Out   RepairSink
}

func RegisterRepair(in RepairInputs) error {
	action, err := storage.Repair(in.Store)
	if err != nil {
		return err
	}
	return in.Out.AddRepair(action)
}
