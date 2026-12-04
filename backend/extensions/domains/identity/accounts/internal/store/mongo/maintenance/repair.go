package maintenance

import (
	"context"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"math"
)

type source = struct{ Collection, Value, Group string }
type sequencePlan = struct {
	ID, Namespace string
	Version       int
	Maximum       int64
	SeedEmpty     bool
	Sources       []source
	Counter       func(context.Context, int64) string
}
type RepairBuilder interface {
	SequenceRepair(sequencePlan) (port.Repair, error)
}

func Repair(native RepairBuilder) (port.Repair, error) {
	return native.SequenceRepair(sequencePlan{
		ID: "accounts.uid", Version: 1, Namespace: "user", Maximum: math.MaxInt64, SeedEmpty: false,
		Sources: []source{{Collection: "user-auths", Value: "uid", Group: ""}},
		Counter: func(_ context.Context, group int64) string { return "user" },
	})
}
