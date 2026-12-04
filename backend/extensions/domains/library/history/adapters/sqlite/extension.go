package sqlite

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/history"
	store "github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/store/sqlite"
)

type Database interface{ store.Database }
type Filtering interface{ history.Filtering }
type FilterSources struct {
	Database Database
	Observer telemetry.Observer
	Videos   interface{ HistoryVideoSourceV1() string }
	Profiles interface{ CommunityProfileSourceV1() string }
}

func BindFilter(in FilterSources) (query Filtering, err error) {
	return store.Filter{Database: in.Database, Observer: in.Observer, Videos: in.Videos, Profiles: in.Profiles}, nil
}

type WriteInputs struct {
	Database     Database
	Transactions transaction.Transactor
	Boundary     transaction.Boundary
}

func BindWriter(in WriteInputs) (result api.Writer, err error) {
	return store.Writer{Database: in.Database, Tx: in.Transactions, Boundary: in.Boundary}, nil
}

type Setup = struct {
	ID         string
	Version    int
	Statements []string
}
type SetupSink interface{ AddSetup(Setup) error }

func RegisterSetups(sink SetupSink) error {
	return sink.AddSetup(Setup{ID: "history", Version: 1, Statements: store.Schema()})
}

type InspectionInputs struct {
	Database Database
	Out      maintenance.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	return in.Out.AddInspection(store.Inspection(in.Database))
}
