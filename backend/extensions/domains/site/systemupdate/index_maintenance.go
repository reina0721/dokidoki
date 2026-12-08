package systemupdate

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/systemupdate/internal/maintenance"
)

type InspectionInputs struct {
	Store datastore.Store
	Out   port.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	if in.Out == nil || in.Store == nil {
		return errors.New("domains.systemupdate.index-inspections requires datastore store and inspection sink")
	}
	return in.Out.AddInspection(maintenance.Inspection(in.Store))
}
