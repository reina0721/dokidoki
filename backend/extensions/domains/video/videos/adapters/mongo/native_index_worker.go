package mongo

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/mongo/indexrepair"
)

type InventoryInputs struct {
	Database   Database
	Enrollment videos.IndexEnrollment
}

func BindInventory(in InventoryInputs) (out videos.IndexInventory, err error) {
	return indexrepair.Inventory{DB: in.Database, Work: in.Enrollment}, nil
}
