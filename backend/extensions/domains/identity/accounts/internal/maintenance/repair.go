package maintenance

import (
	"context"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"math"
)

func Repair(conn docconn.Connection) (port.Repair, error) {
	return docconn.NewSequenceBuilder(conn).SequenceRepair(docconn.SequencePlan{
		ID: "accounts.uid", Version: 1, Namespace: "user", Maximum: math.MaxInt64, SeedEmpty: false,
		Sources: []docconn.SequenceSource{{Collection: "user-auths", Value: "uid", Group: ""}},
		Counter: func(_ context.Context, group int64) string { return "user" },
	})
}
