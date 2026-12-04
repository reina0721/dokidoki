package sqlite

import (
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	store "github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/store/sqlite"
)

func RegisterMaintenanceSetup(sink SetupSink) error {
	return sink.AddSetup(Setup{ID: "accounts-maintenance", Version: 1, Statements: store.MaintenanceSchema()})
}

type InspectionInputs struct {
	Database Database
	Out      port.InspectionSink
}

func RegisterInspection(in InspectionInputs) error {
	return in.Out.AddInspection(store.Inspection(in.Database))
}

type RetentionInputs struct {
	Database Database
	Out      port.RetentionSink
}

func RegisterRetention(in RetentionInputs) error {
	return in.Out.AddReport(store.Retention(in.Database))
}

type RepairInputs struct {
	Database Database
	Boundary store.Joined
	Out      interface{ AddRepair(port.Repair) error }
}

func RegisterRepair(in RepairInputs) error {
	r, err := store.UIDRepair(in.Database, in.Boundary)
	if err != nil {
		return err
	}
	return in.Out.AddRepair(r)
}
