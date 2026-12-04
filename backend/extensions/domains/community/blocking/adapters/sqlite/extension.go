package sqlite

import (
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/list"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/mutation"
	store "github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/store/sqlite"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/visibility"
)

type Database interface{ store.Database }
type Profiles interface{ CommunityProfileSourceV1() string }
type Tags interface{ list.TagDocuments }
type Writes interface{ mutation.RuleWrites }
type Rules interface{ visibility.Reader }
type Lists interface{ list.Reader }
type ListInputs struct {
	Database     Database
	Profiles     Profiles
	Tags         Tags
	Transactions transaction.Transactor
	Observer     telemetry.Observer
}

type WriteInputs struct {
	Database Database
	Boundary store.Joined
}

func BindWrites(in WriteInputs) (result Writes, err error) {
	if in.Database == nil || in.Boundary == nil {
		return nil, errors.New("missing community write transaction")
	}
	return &store.Blocks{DB: in.Database, Boundary: in.Boundary}, nil
}

type Setup = struct {
	ID         string
	Version    int
	Statements []string
}
type SetupSink interface{ AddSetup(Setup) error }

func RegisterSetup(sink SetupSink) error {
	return sink.AddSetup(Setup{ID: "blocking", Version: 1, Statements: store.Schema()})
}

type InspectionInputs struct {
	Database Database
	Out      maintenance.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	return in.Out.AddInspection((&store.Blocks{DB: in.Database}).Inspection())
}
func BindRules(db Database) (result Rules, err error)             { return &store.Blocks{DB: db}, nil }
func BindRelations(db Database) (result api.Relations, err error) { return &store.Blocks{DB: db}, nil }
func BindList(in ListInputs) (reader Lists, err error) {
	return &store.Blocks{DB: in.Database, Tx: in.Transactions, Profiles: in.Profiles, Tags: in.Tags, Observer: in.Observer}, nil
}
