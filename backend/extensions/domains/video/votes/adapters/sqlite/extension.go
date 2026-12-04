package sqlite

import (
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/ballot"
	store "github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/store/sqlite"
)

type Database interface{ store.Database }
type Facts interface{ ballot.Facts }
type Inputs struct {
	Database Database
	Boundary store.Joined
}

func BindVoteReader(db Database) (reader votes.ReadStore, err error) {
	return store.Reader{DB: db}, nil
}
func BindFacts(in Inputs) (result Facts, err error) {
	return store.Facts{Reader: store.Reader{DB: in.Database}, Boundary: in.Boundary}, nil
}

type Setup = struct {
	ID         string
	Version    int
	Statements []string
}
type SetupSink interface{ AddSetup(Setup) error }

func RegisterSetup(sink SetupSink) error {
	return sink.AddSetup(Setup{ID: "video-vote", Version: 1, Statements: store.Schema()})
}

type InspectionInputs struct {
	Reader Database
	Out    port.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	return in.Out.AddInspection(port.Inspection{ID: "votes", Version: 1, Inspect: (store.Reader{DB: in.Reader}).Inspect})
}
