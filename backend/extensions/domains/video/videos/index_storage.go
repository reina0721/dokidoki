package videos

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/indexrepair"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type InventoryInputs struct {
	Connection dbconn.Connection
	Enrollment IndexEnrollment
}

func BindInventory(in InventoryInputs) (out IndexInventory, err error) {
	return indexrepair.Inventory{DB: in.Connection, Work: in.Enrollment}, nil
}

type RestoreInputs struct {
	Connection   dbconn.Connection
	Transactions transaction.Transactor
	Index        publication.Index
}

func BindRestorer(in RestoreInputs) (out IndexRestorer, err error) {
	service := publication.Service{Writes: persistence.NewWriter(in.Connection, in.Transactions, nil, nil, nil, nil), Index: in.Index}
	return indexrepair.Restore{Next: service}, nil
}
