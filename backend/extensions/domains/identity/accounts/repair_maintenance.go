package accounts

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"math"
)

type RepairSink interface {
	AddRepair(maintenance.Repair) error
}

func RegisterRepair(out RepairSink) error {
	return out.AddRepair(maintenance.Repair{
		ID: "accounts.uid", Version: 1, Namespace: "user", Maximum: math.MaxInt64, SeedEmpty: false,
		Sources: []maintenance.Source{{Collection: "user-auths", Value: "uid", Group: ""}},
		Counter: func(_ context.Context, group int64) string { return "user" },
	})
}
