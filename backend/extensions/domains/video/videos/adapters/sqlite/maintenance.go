package sqlite

import (
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	native "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/sqlite/maintenance"
)

type InspectionInputs struct {
	Database Database
	Out      port.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	return in.Out.AddInspection(native.Inspect(in.Database))
}

type RetentionInputs struct {
	Database Database
	Reports  port.RetentionSink
}

func RegisterRetention(in RetentionInputs) error {
	return in.Reports.AddReport(native.Retention(in.Database))
}

type RepairInputs struct {
	Database Database
	Boundary native.Joined
	Out      interface{ AddRepair(port.Repair) error }
}

func RegisterRepair(in RepairInputs) error {
	r, err := native.Repair(in.Database, in.Boundary)
	if err != nil {
		return err
	}
	return in.Out.AddRepair(r)
}
