package mongomaintenance

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/system/mongomaintenance/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/system/mongomaintenance/internal/migrations"
)

type RepairRunner = maintenance.RepairRunner
type RepairBuilder = migrations.SequenceBuilder

type NativeRepairInputs struct {
	Database   Database
	Transactor transaction.Transactor
}
type RepairOutputs struct {
	Builder RepairBuilder
	Runner  RepairRunner
}

func BindRepairStep(in NativeRepairInputs) (result RepairOutputs, err error) {
	return RepairOutputs{Builder: migrations.SequenceBuilder{Handle: in.Database}, Runner: migrations.Runner{Handle: in.Database, Tx: in.Transactor}}, nil
}
