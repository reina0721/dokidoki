package sqlite

import (
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	native "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store/sqlite"
)

type InspectionInputs struct {
	Reader Database
	Out    port.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	return in.Out.AddInspection(native.Inspection(in.Reader))
}
