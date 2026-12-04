package profiles

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/store"
)

func BindAssetInspection(db Connection) (reader media.Reader, err error) {
	return store.AssetReader{Database: db}, nil
}
