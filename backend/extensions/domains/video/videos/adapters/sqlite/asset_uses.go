package sqlite

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/sqlite/assetuses"
)

func BindAssetInspection(db Database) (reader media.Reader, err error) {
	return assetuses.Reader{DB: db}, nil
}
func RegisterInventorySetup(sink SetupSink) error {
	return sink.AddSetup(Setup{ID: "videos-inventory-v1", Version: 1, Statements: assetuses.Schema()})
}
