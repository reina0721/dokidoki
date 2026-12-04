package feedgroups

import (
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
	storage "github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type AccountDirectory = store.AccountDirectory
type AssetReferences = store.AssetReferences

func BindAuthors(db dbconn.Connection) (result api.Authors, err error) {
	return &store.FeedGroups{Database: db}, nil
}

type StoreInputs struct {
	Connection   dbconn.Connection
	Transactions transaction.Transactor
	Accounts     AccountDirectory
	References   AssetReferences
}

func BindRepository(in StoreInputs) (result api.Repository, err error) {
	return &store.FeedGroups{
		Database:   in.Connection,
		Tx:         in.Transactions,
		Accounts:   in.Accounts,
		References: in.References,
	}, nil
}

type SetupInputs struct{ Setups dbconn.Preparations }

func RegisterSetup(in SetupInputs) error {
	return in.Setups.AddSetup(store.Preparation())
}

type InspectionInputs struct {
	Connection dbconn.Connection
	Out        port.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	return in.Out.AddInspection(storage.Inspection(in.Connection))
}
