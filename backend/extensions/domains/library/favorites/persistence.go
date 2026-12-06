package favorites

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type VideoResolver = store.VideoResolver
type VideoCards = store.VideoCards
type AccountDirectory = store.AccountDirectory
type Privacy = store.Privacy
type Following = store.Following
type BlockRelations = store.BlockRelations

type StoreInputs struct {
	Database     dbconn.Connection
	Transactions transaction.Transactor
	Videos       VideoResolver
	Cards        VideoCards
	Accounts     AccountDirectory
	Privacy      Privacy
	Following    Following
	Blocking     BlockRelations
}

func BindRepository(in StoreInputs) (result Repository, err error) {
	return store.New(in.Database, in.Transactions, store.Dependencies{
		Videos:    in.Videos,
		Cards:     in.Cards,
		Accounts:  in.Accounts,
		Privacy:   in.Privacy,
		Following: in.Following,
		Blocking:  in.Blocking,
	}), nil
}
