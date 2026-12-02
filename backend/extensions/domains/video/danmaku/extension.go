package danmaku

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/persistence"
)

type Database = persistence.Database
type Documents = persistence.Documents
type Visibility = persistence.Visibility

type Reader = api.Reader

func RegisterRead(db Database, adapter Documents, blocking Visibility) (api.Reader, error) {
	return persistence.List{DB: db, Adapter: adapter, Blocking: blocking}, nil
}
