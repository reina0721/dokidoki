package sqlite

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/source"
	store "github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/store/sqlite"
)

type Inputs struct {
	Database store.Database
	Videos   source.Videos
	Profiles source.Profiles
}

func Bind(in Inputs) (result api.Reader, err error) {
	names, err := source.Bind(in.Videos, in.Profiles)
	if err != nil {
		return nil, err
	}
	return store.Reader{DB: in.Database, Names: names}, nil
}
