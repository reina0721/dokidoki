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

func RegisterSetups(out SetupSink, indexes Indexes) error {
	return out.AddSetup(Preparation{ID: "accounts", Order: 20, Suborder: 0, Ensure: func(ctx context.Context, db *mongo.Database) error { return store.Ensure(ctx, db, indexes) }})
}

type DocumentReader = store.DocumentReader
type Sequence = store.Sequence

func RegisterSubject(db api.Database, documents DocumentReader) (api.Subjects, api.RoleSource, api.ProfileProjection, error) {
	s := store.New(db, nil)
	return s, s, &store.ProfileRead{Database: db, Documents: documents}, nil
}
func RegisterStore(db api.Database, tx transaction.Transactor) (api.CredentialStore, api.Factors, api.Bootstrap, api.Roles, api.SessionLock, api.InvitationIssuer, error) {
	return BindStore(db, tx, nil)
}
func BindStore(db api.Database, tx transaction.Transactor, seq Sequence) (api.CredentialStore, api.Factors, api.Bootstrap, api.Roles, api.SessionLock, api.InvitationIssuer, error) {
	s := store.NewWithSequence(db, tx, seq)
	return s, s, s, s, s, s, nil
}
