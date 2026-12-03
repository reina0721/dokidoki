package danmaku

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/persistence"
)

type Database = persistence.Database
type Documents = persistence.Documents
type Visibility = persistence.Visibility

type Reader = api.Reader

type ReadInputs struct {
	Database  Database
	Documents Documents
	Blocking  Visibility
}

func BindRead(in ReadInputs) (result api.Reader, bindErr error) {
	return persistence.List{DB: in.Database, Adapter: in.Documents, Blocking: in.Blocking}, nil
}

func RegisterRead(db Database, adapter Documents, blocking Visibility) (api.Reader, error) {
	return BindRead(ReadInputs{Database: db, Documents: adapter, Blocking: blocking})
}
