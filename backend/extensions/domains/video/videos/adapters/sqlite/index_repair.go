package sqlite

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexstate"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/sqlite/indexrepair"
)

type RepairSettings = indexstate.Settings

func LoadIndexIntents(ctx context.Context, section config.Section) (RepairSettings, error) {
	return indexstate.Load(ctx, section)
}

type IndexIntentsInputs struct {
	Settings RepairSettings
	Database Database
	Boundary transaction.Boundary
}
type RepairOutputs struct {
	Publication videos.PublicationIntents
	Prepare     videos.Preparation
	Work        videos.IndexClaims
	Operator    videos.IndexOperator
	Enroll      videos.IndexEnrollment
}

func RegisterIndexIntents(in IndexIntentsInputs) (out RepairOutputs, err error) {
	l := indexrepair.Ledger{DB: in.Database, Boundary: in.Boundary, Cfg: in.Settings.Normalized()}
	return RepairOutputs{Publication: l, Prepare: l, Work: l, Operator: l, Enroll: l}, nil
}

type InventoryInputs struct {
	Database     Database
	Transactions transaction.Transactor
	Enrollment   videos.IndexEnrollment
}

func BindInventory(in InventoryInputs) (out videos.IndexInventory, err error) {
	return indexrepair.Inventory{DB: in.Database, Tx: in.Transactions, Work: in.Enrollment}, nil
}
func RegisterIndexSetup(sink SetupSink) error {
	return sink.AddSetup(Setup{ID: "videos-index-v1", Version: 1, Statements: indexrepair.Schema()})
}
