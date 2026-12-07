package videos

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/indexrepair"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type InventoryInputs struct {
	Connection docconn.Connection
	Enrollment IndexEnrollment
}

func BindInventory(in InventoryInputs) (out IndexInventory, err error) {
	return indexrepair.Inventory{DB: in.Connection, Work: in.Enrollment}, nil
}

type RestoreInputs struct {
	Connection   docconn.Connection
	Transactions transaction.Transactor
	Index        persistence.SearchWriter
	Tags         persistence.TagTerms
}

func BindRestorer(in RestoreInputs) (out IndexRestorer, err error) {
	st := &persistence.VideoStore{
		DB:    in.Connection,
		Tx:    in.Transactions,
		Index: in.Index,
		Tags:  in.Tags,
	}
	return indexrepair.Restore{Next: st}, nil
}
