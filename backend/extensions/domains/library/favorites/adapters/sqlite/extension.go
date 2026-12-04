package sqlite

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/api"
	store "github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/internal/store/sqlite"
)

type Setup = struct {
	ID         string
	Version    int
	Statements []string
}
type SetupSink interface{ AddSetup(Setup) error }

func RegisterSetup(sink SetupSink) error {
	return sink.AddSetup(Setup{ID: "favorites", Version: 1, Statements: store.Schema()})
}

type StoreInputs struct {
	Database     store.Database
	Transactions transaction.Transactor
	Boundary     store.Joined
}

func BindRepository(in StoreInputs) (result api.Repository, err error) {
	if in.Database == nil || in.Transactions == nil || in.Boundary == nil {
		return nil, errors.New("favorites requires a SQLite database and transaction boundary")
	}
	return store.Store{Database: in.Database, Transactions: in.Transactions, Boundary: in.Boundary}, nil
}

type InspectionInputs struct {
	Database store.Database
	Out      maintenance.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	return in.Out.AddInspection(store.Inspection(in.Database))
}
