package profiles

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/store"
)

type OperationInputs struct {
	References   store.AssetReferences
	Transactions transaction.Transactor
	Database     Connection
	Accounts     AccountDirectory
	Restrictions AccountRestrictions
	Blocking     Blocking
	Following    Following
	Cards        api.CardInvalidator
	Clock        clock.Source
}

func BindOperations(in OperationInputs) (result Operations, err error) {
	return &store.Profiles{
		References:   in.References,
		Tx:           in.Transactions,
		Clock:        in.Clock,
		Database:     in.Database,
		Accounts:     in.Accounts,
		Restrictions: in.Restrictions,
		Blocking:     in.Blocking,
		Following:    in.Following,
		Cards:        in.Cards,
	}, nil
}

type PublicOutputs struct {
	Sender          api.CommentSender
	Uploader        api.UploaderCheck
	Cards           api.Cards
	Preferences     api.Preferences
	CardInvalidator api.CardInvalidator
}

func BindPublic(in ReadInputs) (out PublicOutputs, err error) {
	p, err := store.NewSenderFacts(in.Database, in.Cache)
	if err != nil {
		return PublicOutputs{}, err
	}
	return PublicOutputs{
		Sender:          p,
		Uploader:        p,
		Cards:           p,
		Preferences:     p,
		CardInvalidator: p,
	}, nil
}
