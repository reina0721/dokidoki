package videos

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/indexrepair"
)

type InventoryInputs struct {
	Store      datastore.Store
	Enrollment IndexEnrollment
}

func BindInventory(in InventoryInputs) (out IndexInventory, err error) {
	return indexrepair.Inventory{Store: in.Store, Work: in.Enrollment}, nil
}

type RestoreInputs struct {
	Store datastore.Store
	Index persistence.SearchWriter
	Tags  persistence.TagTerms
}

func BindRestorer(in RestoreInputs) (out IndexRestorer, err error) {
	st := &persistence.VideoStore{
		Store: in.Store,
		Index: in.Index,
		Tags:  in.Tags,
	}
	return indexrepair.Restore{Next: st}, nil
}
