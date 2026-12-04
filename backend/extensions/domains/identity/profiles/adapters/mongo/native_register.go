package mongo

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/store/mongo"
)

type Operations interface{ profile.Operations }

type CompositeInputs struct {
	Database     store.Source
	Documents    store.Documents
	AccountFacts profile.AccountSource
	Invitations  profile.InvitationLinks
	Transactions transaction.Transactor
}

func BindComposite(in CompositeInputs) (result api.Composite, err error) {
	records := &store.Profiles{Database: in.Database, Adapter: in.Documents, AuthFields: in.AccountFacts, Invitations: in.Invitations, Tx: in.Transactions}
	return store.Composite{Records: records, PrivateViews: profile.PrivateViews{Accounts: in.AccountFacts, Invitations: in.Invitations, Records: records, Tx: in.Transactions}}, nil
}

type OperationInputs struct {
	AccountFacts profile.AccountSource
	References   store.AssetReferences
	Transactions transaction.Transactor
	Database     store.Source
	Documents    store.Documents
	Subjects     Accounts
	Blocking     Blocking
	Following    Following
	Clock        clock.Source
}

func BindOperations(in OperationInputs) (result Operations, err error) {
	return struct{ Operations }{&store.Profiles{AuthFields: in.AccountFacts, References: in.References, Tx: in.Transactions, Clock: in.Clock, Database: in.Database, Adapter: in.Documents, Accounts: in.Subjects, Blocking: in.Blocking, Following: in.Following}}, nil
}

type senderView interface{ api.CommentSender }

type PublicOutputs struct {
	RoleIdentity api.RoleIdentitySource
	Sender       api.CommentSender
	Uploader     api.UploaderCheck
}

func BindPublic(in ReadInputs) (out PublicOutputs, err error) {
	p := store.SenderFacts{Database: in.Database, Adapter: in.Documents}
	return PublicOutputs{RoleIdentity: p, Sender: struct{ senderView }{p}, Uploader: struct{ api.UploaderCheck }{p}}, nil
}
