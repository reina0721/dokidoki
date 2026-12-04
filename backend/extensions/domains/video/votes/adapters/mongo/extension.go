package mongo

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/ballot"
	store "github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/store/mongo"
)

type Database interface{ store.Database }
type Inputs struct {
	Database Database
	Boundary store.Joined
}
type Facts interface{ ballot.Facts }

func BindVoteReader(db Database) (reader votes.ReadStore, err error) { return store.Votes{DB: db}, nil }
func BindFacts(in Inputs) (result Facts, err error) {
	return store.Facts{Votes: store.Votes{DB: in.Database}, Boundary: in.Boundary}, nil
}
