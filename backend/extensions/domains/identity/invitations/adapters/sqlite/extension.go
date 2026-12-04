package sqlite

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/api"
	store "github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/store/sqlite"
)

type Database = store.Database
type Setup = struct {
	ID         string
	Version    int
	Statements []string
}
type Setups interface{ AddSetup(Setup) error }

func RegisterSetups(s Setups) error { return s.AddSetup(Setup{"invitations", 1, store.Schema()}) }

type Outputs struct {
	Records api.Records
	Links   api.ProfileLinks
}

func BindRecords(db Database) (out Outputs, err error) {
	if db == nil {
		return out, errors.New("missing invitation database")
	}
	s := store.Store{DB: db}
	return Outputs{Records: s, Links: s}, nil
}

type InspectionInputs struct {
	Database Database
	Out      maintenance.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	return in.Out.AddInspection(store.Store{DB: in.Database}.Inspection())
}
