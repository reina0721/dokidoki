package comments

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/persistence"
)

type Database = persistence.Database
type Documents = persistence.Documents
type CommentFilter = persistence.CommentFilter
type ProfileLookup = persistence.ProfileLookup

type Reader = api.Reader

func RegisterRead(db Database, adapter Documents, blocking CommentFilter, profiles ProfileLookup) (api.Reader, error) {
	return BindRead(ReadInputs{
		Database:  db,
		Documents: adapter,
		Blocking:  blocking,
		Profiles:  profiles,
		Observer:  nil,
	})
}

type ReadInputs struct {
	Database  Database
	Documents Documents
	Blocking  CommentFilter
	Profiles  ProfileLookup
	Observer  telemetry.Observer
}

func BindRead(in ReadInputs) (result api.Reader, bindErr error) {
	return persistence.List{DB: in.Database, Adapter: in.Documents, Blocking: in.Blocking, Profiles: in.Profiles, Observer: in.Observer}, nil
}
