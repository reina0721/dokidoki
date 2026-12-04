package mongo

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/store/mongo"
)

func BindAssetInspection(db Database) (reader media.Reader, err error) {
	return store.AssetReader{Database: db}, nil
}
