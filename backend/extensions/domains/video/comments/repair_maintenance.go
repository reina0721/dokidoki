package comments

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	storage "github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/maintenance"
)

type RepairSink interface{ AddRepair(port.Repair) error }
type RepairInputs struct {
	Store datastore.Store
	Out   RepairSink
}

func RegisterRepair(in RepairInputs) error {
	for _, fn := range []func(datastore.Store) (port.Repair, error){
		storage.Repair,
		storage.RepairUUIDFloor,
		storage.RepairVoteCounters,
	} {
		action, err := fn(in.Store)
		if err != nil {
			return err
		}
		if err := in.Out.AddRepair(action); err != nil {
			return err
		}
	}
	return nil
}
