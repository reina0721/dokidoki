package maintenance

import (
	"errors"

	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	job "github.com/reina0721/dokidoki/backend/extensions/system/maintenance/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/system/maintenance/internal/runner"
)

type RepairRunner = job.RepairRunner
type RepairInputs struct {
	Checkpoints port.Checkpoints
	Boundary    runner.Boundary
}

func BindRepairRunner(in RepairInputs) (result RepairRunner, err error) {
	if in.Checkpoints == nil || in.Boundary == nil {
		return nil, errors.New("missing maintenance dependency")
	}
	return runner.Runner{Store: in.Checkpoints, Boundary: in.Boundary}, nil
}
