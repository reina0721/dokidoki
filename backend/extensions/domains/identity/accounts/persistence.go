package accounts

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/store"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Preparation = struct {
	ID       string
	Order    int
	Suborder int
	Ensure   func(context.Context, *mongo.Database) error
}
type SetupSink interface{ AddSetup(Preparation) error }
type Indexes interface {
	EnsureUniqueFields(context.Context, *mongo.Collection, ...string) error
}

type SetupInputs struct {
	Setups  SetupSink
	Indexes Indexes
}

func RegisterSetups(in SetupInputs) error {
	return in.Setups.AddSetup(Preparation{ID: "accounts", Order: 20, Suborder: 0, Ensure: func(ctx context.Context, db *mongo.Database) error { return store.Ensure(ctx, db, in.Indexes) }})
}

type DocumentReader = store.DocumentReader
type Sequence = store.Sequence

type SubjectInputs struct {
	Database  api.Database
	Documents DocumentReader
}

type SubjectOutputs struct {
	Subjects          api.Subjects
	RoleSource        api.RoleSource
	ProfileProjection api.ProfileProjection
}

func BindSubject(in SubjectInputs) (result SubjectOutputs, err error) {
	s := store.New(in.Database, nil)
	return SubjectOutputs{
		Subjects:          s,
		RoleSource:        s,
		ProfileProjection: &store.ProfileRead{Database: in.Database, Documents: in.Documents},
	}, nil
}

func RegisterSubject(db api.Database, documents DocumentReader) (api.Subjects, api.RoleSource, api.ProfileProjection, error) {
	result, err := BindSubject(SubjectInputs{
		Database:  db,
		Documents: documents,
	})
	return result.Subjects, result.RoleSource, result.ProfileProjection, err
}
func RegisterStore(db api.Database, tx transaction.Transactor) (api.CredentialStore, api.Factors, api.Bootstrap, api.Roles, api.SessionLock, api.InvitationIssuer, error) {
	result, err := BindStore(StoreInputs{Database: db, Transactions: tx})
	return result.Credentials, result.Factors, result.Bootstrap, result.Roles, result.SessionLock, result.InvitationIssuer, err
}

type StoreInputs struct {
	Database     api.Database
	Transactions transaction.Transactor
	Sequence     Sequence
}

type StoreOutputs struct {
	Credentials      api.CredentialStore
	Factors          api.Factors
	Bootstrap        api.Bootstrap
	Roles            api.Roles
	SessionLock      api.SessionLock
	InvitationIssuer api.InvitationIssuer
}

func BindStore(in StoreInputs) (result StoreOutputs, err error) {
	s := store.NewWithSequence(in.Database, in.Transactions, in.Sequence)
	return StoreOutputs{
		Credentials:      s,
		Factors:          s,
		Bootstrap:        s,
		Roles:            s,
		SessionLock:      s,
		InvitationIssuer: s,
	}, nil
}
