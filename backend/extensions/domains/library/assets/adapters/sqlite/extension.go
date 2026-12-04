package sqlite

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/store/sqlite"
)

type Inputs struct {
	Database store.Database
	Boundary transaction.Boundary
}
type Outputs struct {
	Journal    api.Journal
	References api.References
	Completion api.CompletionStore
}

func BindStore(in Inputs) (out Outputs, err error) {
	if in.Database == nil || in.Boundary == nil {
		return out, errors.New("missing asset storage dependency")
	}
	s := store.Store{DB: in.Database, Boundary: in.Boundary}
	return Outputs{Journal: s, References: s, Completion: s}, nil
}

type Setup = struct {
	ID         string
	Version    int
	Statements []string
}
type Setups interface{ AddSetup(Setup) error }

func RegisterSetups(s Setups) error {
	if err := s.AddSetup(Setup{ID: "assets", Version: 1, Statements: store.Schema()}); err != nil {
		return err
	}
	return s.AddSetup(Setup{ID: "assets-upload-completion", Version: 1, Statements: store.CompletionSchema()})
}

type Database interface{ store.Database }

func BindInventory(db Database) (result api.InventoryFacts, err error) {
	return store.Store{DB: db}, nil
}
