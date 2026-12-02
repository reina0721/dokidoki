package comments

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/persistence"
)

type Database = persistence.Database
type Documents = persistence.Documents
type CommentFilter = persistence.CommentFilter
type ProfileLookup = persistence.ProfileLookup

type Reader = api.Reader

func RegisterRead(db Database, adapter Documents, blocking CommentFilter, profiles ProfileLookup) (api.Reader, error) {
	return persistence.List{DB: db, Adapter: adapter, Blocking: blocking, Profiles: profiles}, nil
}
