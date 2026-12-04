package mongo

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/store/mongo"
	driver "go.mongodb.org/mongo-driver/v2/mongo"
)

type Preparation = struct {
	ID       string
	Order    int
	Suborder int
	Ensure   func(context.Context, *driver.Database) error
}
type SetupSink interface{ AddSetup(Preparation) error }
type Indexes interface {
	EnsureUniqueFields(context.Context, *driver.Collection, ...string) error
}

type SetupInputs struct {
	Setups  SetupSink
	Indexes Indexes
}

func RegisterSetups(in SetupInputs) error {
	return in.Setups.AddSetup(Preparation{ID: "accounts", Order: 20, Suborder: 0, Ensure: func(ctx context.Context, db *driver.Database) error { return store.Ensure(ctx, db, in.Indexes) }})
}

func BindSubject(db Database) (subjects api.Subjects, err error) {
	return store.New(db, nil), nil
}

type Database = store.Database

type StoreInputs struct {
	Database     Database
	Transactions transaction.Transactor
}

type StoreOutputs struct {
	UIDs             api.UIDSequence
	Rotation         api.SessionRotation
	Membership       api.RoleMembershipSource
	Credentials      api.CredentialStore
	Factors          api.Factors
	Bootstrap        api.Bootstrap
	Roles            api.Roles
	SessionLock      api.SessionLock
	InvitationIssuer api.InvitationIssuer
}

func BindStore(in StoreInputs) (result StoreOutputs, err error) {
	s := store.New(in.Database, in.Transactions)
	return StoreOutputs{
		UIDs: s, Rotation: s, Membership: s, Credentials: s,
		Factors:          s,
		Bootstrap:        s,
		Roles:            s,
		SessionLock:      s,
		InvitationIssuer: s,
	}, nil
}

func BindProfileSource(db Database) (result api.ProfileSource, err error) {
	return store.New(db, nil), nil
}

type ExportInputs struct {
	Setups  SetupSink
	Indexes store.ReadViews
}

func RegisterReadExports(in ExportInputs) error {
	return in.Setups.AddSetup(Preparation{ID: "accounts.read-exports", Order: 21, Suborder: 0, Ensure: func(ctx context.Context, db *driver.Database) error { return store.EnsureExports(ctx, db, in.Indexes) }})
}
