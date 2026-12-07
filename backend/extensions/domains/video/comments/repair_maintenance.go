package comments

import (
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	storage "github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type RepairSink interface{ AddRepair(port.Repair) error }
type RepairInputs struct {
	Connection docconn.Connection
	Out        RepairSink
}

func RegisterRepair(in RepairInputs) error {
	for _, fn := range []func(docconn.Connection) (port.Repair, error){
		storage.Repair,
		storage.RepairUUIDFloor,
		storage.RepairVoteCounters,
	} {
		action, err := fn(in.Connection)
		if err != nil {
			return err
		}
		if err := in.Out.AddRepair(action); err != nil {
			return err
		}
	}
	return nil
}
