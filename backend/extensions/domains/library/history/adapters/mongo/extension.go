package mongo

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/history"
	store "github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/store/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Database interface{ store.Database }
type Filtering interface{ history.Filtering }
type FilterSources struct {
	Database  Database
	Observer  telemetry.Observer
	Videos    interface{ HistoryVideoSourceV1() string }
	Profiles  interface{ CommunityProfileSourceV1() string }
	Documents store.Documents
}

func BindFilter(in FilterSources) (query Filtering, err error) {
	return store.Filter{Database: in.Database, Observer: in.Observer, Videos: in.Videos, Profiles: in.Profiles, Docs: in.Documents}, nil
}

type Setup = struct {
	ID       string
	Order    int
	Suborder int
	Ensure   func(context.Context, *mongo.Database) error
}
type SetupSink interface{ AddSetup(Setup) error }

type CollectionSource = store.CollectionSource
type Indexes = store.Indexes

func RegisterWatch(database Database, docs CollectionSource) (api.Recorder, error) {
	return store.Writer{Database: database, Docs: docs}, nil
}

type SetupInputs struct {
	Setups  SetupSink
	Indexes Indexes
}

func RegisterSetups(in SetupInputs) error {
	return in.Setups.AddSetup(Setup{ID: "history", Order: 80, Ensure: store.EnsureLookup(in.Indexes)})
}

type WriteInputs struct {
	Boundary  transaction.Boundary
	Database  Database
	Documents CollectionSource
}

func BindWriter(in WriteInputs) (result api.Writer, err error) {
	if in.Boundary == nil {
		return nil, errors.New("missing history transaction boundary")
	}
	return store.Writer{Database: in.Database, Docs: in.Documents, Boundary: in.Boundary}, nil
}
