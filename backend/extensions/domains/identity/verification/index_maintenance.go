package verification

import (
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	storage "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type InspectionInputs struct {
	Connection docconn.Connection
	Out        port.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	return in.Out.AddInspection(storage.Inspection(in.Connection))
}
