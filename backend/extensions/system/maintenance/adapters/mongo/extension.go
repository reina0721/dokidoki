package mongo

import (
	"errors"

	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	store "github.com/reina0721/dokidoki/backend/extensions/system/maintenance/internal/store/mongo"
)

type CheckpointInputs struct {
	Database store.Database
	Boundary store.Joined
}

func BindCheckpoints(in CheckpointInputs) (result port.Checkpoints, err error) {
	if in.Database == nil || in.Boundary == nil {
		return nil, errors.New("missing maintenance checkpoint dependency")
	}
	return store.Store{Database: in.Database, Boundary: in.Boundary}, nil
}

type RepairStepInputs struct{ Database store.Database }

type RepairBuilder interface {
	SequenceRepair(store.SequencePlan) (port.Repair, error)
}

func BindRepairStep(in RepairStepInputs) (result RepairBuilder, err error) {
	if in.Database == nil {
		return result, errors.New("missing sequence repair database")
	}
	return store.SequenceBuilder{Handle: in.Database}, nil
}
