package feedgroups

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

func BindAssetInspection(db dbconn.Connection) (reader media.Reader, err error) {
	return store.NewAssetReader(db), nil
}
