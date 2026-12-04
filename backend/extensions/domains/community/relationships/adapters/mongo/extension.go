package mongo

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/relations"
	store "github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/store/mongo"
)

type Database interface{ store.Database }
type ProfileSource interface{ CommunityProfileSourceV1() string }
type PageInputs struct {
	Database Database
	Profiles ProfileSource
}
type ReadOutputs struct {
	Following   api.Following
	FeedAuthors api.FeedAuthors
}

func BindRead(db Database) (result ReadOutputs, err error) {
	s := &store.Feed{DB: db}
	return ReadOutputs{s, s}, nil
}

type Writes interface{ relations.WritePort }
type Pages interface{ relations.PagePort }

func BindWrites(db Database) (result Writes, err error) { return &store.Feed{DB: db}, nil }
func BindList(in PageInputs) (result Pages, err error) {
	return &store.Feed{DB: in.Database, Profiles: in.Profiles}, nil
}
func RegisterRead(db Database) (api.Following, api.FeedAuthors, error) {
	out, err := BindRead(db)
	return out.Following, out.FeedAuthors, err
}
