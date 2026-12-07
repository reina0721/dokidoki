package videos

import (
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	storage "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type RepairSink interface{ AddRepair(port.Repair) error }
type RepairInputs struct {
	Connection docconn.Connection
	Out        RepairSink
}

func RegisterRepair(in RepairInputs) error {
	action, err := storage.Repair(in.Connection)
	if err != nil {
		return err
	}
	return in.Out.AddRepair(action)
}
