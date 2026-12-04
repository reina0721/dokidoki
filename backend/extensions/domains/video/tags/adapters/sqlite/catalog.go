package sqlite

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/catalog"
	store "github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/store/sqlite"
)

type Catalog interface{ catalog.RawStore }
type CatalogInputs struct {
	Database     Database
	Transactions transaction.Transactor
}

func BindRepository(in CatalogInputs) (result Catalog, err error) {
	return store.Store{DB: in.Database, Tx: in.Transactions}, nil
}
func RegisterCatalogSetup(sink SetupSink) error {
	return sink.AddSetup(Setup{ID: "tags-catalog", Version: 1, Statements: store.CatalogSchema()})
}

type InspectionInputs struct {
	Database Database
	Out      maintenance.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	return in.Out.AddInspection(store.Inspection(in.Database))
}
