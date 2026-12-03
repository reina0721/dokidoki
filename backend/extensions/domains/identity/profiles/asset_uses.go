//go:build !dokidoki_independent_store

package profiles

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/store"
)

func BindAssetInspection(db Database) (reader media.Reader, err error) {
	return store.AssetReader{Database: db}, nil
}
