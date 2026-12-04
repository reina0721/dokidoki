package videos

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

func BindAssetInspection(connection dbconn.Connection) (reader media.Reader, err error) {
	return persistence.AssetReader{Database: connection}, nil
}
