//go:build !dokidoki_independent_store

package profiles

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/store"
)

type CompositeInputs struct {
	Database  store.Source
	Documents store.Documents
}

func BindComposite(in CompositeInputs) (result api.Composite, err error) {
	return store.Composite{Records: store.NewProfileReads(&store.Profiles{Database: in.Database, Adapter: in.Documents})}, nil
}

type OperationInputs struct {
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
	return struct{ Operations }{store.NewProfileReads(&store.Profiles{References: in.References, Tx: in.Transactions, Clock: in.Clock, Database: in.Database, Adapter: in.Documents, Accounts: in.Subjects, Blocking: in.Blocking, Following: in.Following})}, nil
}

type senderView interface{ api.CommentSender }

type PublicOutputs struct {
	Sender   api.CommentSender
	Uploader api.UploaderCheck
}

func BindPublic(in ReadInputs) (out PublicOutputs, err error) {
	p := store.SenderFacts{Database: in.Database, Adapter: in.Documents}
	return PublicOutputs{struct{ senderView }{p}, struct{ api.UploaderCheck }{p}}, nil
}
