package mongo

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/persistence"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/persistence/indexrepair"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
)

type InventoryInputs struct {
	Database   Database
	Enrollment videos.IndexEnrollment
}

func BindInventory(in InventoryInputs) (out videos.IndexInventory, err error) {
	return indexrepair.Inventory{DB: in.Database, Work: in.Enrollment}, nil
}

type RestoreInputs struct {
	Database     Database
	Documents    Documents
	Transactions transaction.Transactor
	Index        publication.Index
}

func BindRestorer(in RestoreInputs) (out videos.IndexRestorer, err error) {
	service := publication.Service{Writes: persistence.Writer{DB: in.Database, Docs: in.Documents, Tx: in.Transactions}, Index: in.Index}
	return indexrepair.Restore{Next: service}, nil
}
