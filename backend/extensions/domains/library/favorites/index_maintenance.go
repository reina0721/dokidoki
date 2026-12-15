package favorites

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	storage "github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/internal/maintenance"
)

type InspectionInputs struct {
	Store datastore.Store
	Out   port.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	return in.Out.AddInspection(storage.Inspection(in.Store))
}

type RepairSink interface {
	AddRepair(port.Repair) error
}

type RepairInputs struct {
	Store datastore.Store
	Out   RepairSink
}

func RegisterRepairs(in RepairInputs) error {
	r, err := storage.Repair(in.Store)
	if err != nil {
		return err
	}
	return in.Out.AddRepair(r)
}
