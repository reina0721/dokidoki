package mongo

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexstate"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/mongo/indexrepair"
)

type RepairSettings = indexrepair.Settings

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
	l := indexrepair.New(in.Database, in.Settings)
	return RepairOutputs{indexrepair.Review{Ledger: l, Boundary: in.Boundary}, struct{ videos.Preparation }{l}, struct{ videos.IndexClaims }{l}, struct{ videos.IndexOperator }{l}, struct{ videos.IndexEnrollment }{l}}, nil
}
