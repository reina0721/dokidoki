package systemupdate

import (
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/systemupdate/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type InspectionInputs struct {
	Connection docconn.Connection
	Out        port.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	return in.Out.AddInspection(maintenance.Inspection(in.Connection))
}
