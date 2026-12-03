//go:build !dokidoki_independent_store

package videos

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/persistence"
)

func BindAssetInspection(db Database) (reader media.Reader, err error) {
	return persistence.AssetReader{Database: db}, nil
}
