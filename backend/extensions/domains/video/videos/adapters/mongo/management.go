package mongo

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/persistence"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publicdetail"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/mongo/posting"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Indexes = persistence.Indexes
type SetupSink interface{ AddSetup(Setup) error }

type SetupInputs struct {
	Setups  SetupSink
	Indexes Indexes
}

func RegisterSetup(in SetupInputs) error {
	indexes := in.Indexes

	return in.Setups.AddSetup(Setup{ID: "video-management", Order: 50, Ensure: func(ctx context.Context, db *mongo.Database) error {
		return persistence.EnsureIndexes(ctx, db, indexes)
	}})
}

type Documents = persistence.Documents

func RegisterSubject(database Database) (result api.PostingAuthor, bindErr error) {
	return posting.Authors{DB: database}, nil
}

type DetailSettings = publicdetail.Settings

func LoadDetail(ctx context.Context, cfg config.Section) (DetailSettings, error) {
	return publicdetail.Load(ctx, cfg)
}

type ReadInputs struct {
	Units     spi.UnitSink
	Settings  DetailSettings
	Observer  telemetry.Observer
	Database  Database
	Documents Documents
	Rules     persistence.ContentRules
}

func RegisterRead(in ReadInputs) (result api.Views, err error) {
	strict := persistence.Reader{DB: in.Database, Docs: in.Documents, Profiles: persistence.ProfileJoins{}, Blocking: persistence.HomePolicy{Rules: in.Rules}}
	if !in.Settings.Enabled() {
		if in.Units != nil {
			return strict, in.Units.Add(host.Unit{ID: "domains.videos.adapter.mongo.read"})
		}
		return strict, nil
	}
	if in.Units == nil {
		return nil, errors.New("shared video detail requires a task owner")
	}
	shared := publicdetail.New(strict, persistence.PublicDetails{Reader: strict}, in.Settings, in.Observer)
	unit := shared.Unit()
	unit.ID = "domains.videos.adapter.mongo.read"
	return shared, in.Units.Add(unit)
}

type Subjects = persistence.Accounts
type WriterInputs struct {
	References   persistence.AssetReferences
	Database     Database
	Documents    Documents
	Transactions transaction.Transactor
	Accounts     Subjects
	Profiles     interface {
		HasUploader(context.Context, string) (bool, error)
	}
	Clock clock.Source
}

func BindWriter(in WriterInputs) (result api.Publication, err error) {
	w := persistence.Writer{References: in.References, Clock: in.Clock, IDs: persistence.VideoIDs{DB: in.Database}, DB: in.Database, Docs: in.Documents, Tx: in.Transactions, Accounts: in.Accounts, Profiles: uploaderPresence{in.Profiles}}
	return struct{ api.Publication }{w}, nil
}

type uploaderPresence struct {
	source interface {
		HasUploader(context.Context, string) (bool, error)
	}
}

func (p uploaderPresence) CheckUploader(ctx context.Context, uuid string) error {
	found, err := p.source.HasUploader(ctx, uuid)
	if err != nil {
		return err
	}
	if !found {
		return api.ErrNotFound
	}
	return nil
}
