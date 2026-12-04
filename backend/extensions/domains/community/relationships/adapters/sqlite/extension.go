package sqlite

import (
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/relations"
	store "github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/store/sqlite"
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

type WriteInputs struct {
	Database Database
	Boundary store.Joined
}

func BindWrites(in WriteInputs) (result Writes, err error) {
	if in.Database == nil || in.Boundary == nil {
		return nil, errors.New("missing community write transaction")
	}
	return &store.Feed{DB: in.Database, Boundary: in.Boundary}, nil
}

type Setup = struct {
	ID         string
	Version    int
	Statements []string
}
type SetupSink interface{ AddSetup(Setup) error }

func RegisterSetup(sink SetupSink) error {
	return sink.AddSetup(Setup{ID: "relationships", Version: 1, Statements: store.Schema()})
}
func BindList(in PageInputs) (result Pages, err error) {
	return &store.Feed{DB: in.Database, Profiles: in.Profiles}, nil
}
