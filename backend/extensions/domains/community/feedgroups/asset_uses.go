//go:build !dokidoki_independent_store

package feedgroups

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/store"
)

func BindAssetInspection(db Database) (reader media.Reader, err error) {
	return store.AssetReader{Database: db}, nil
}
