package favorites

import (
	"context"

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

type DefaultVideoFavoriter interface {
	AddVideoToDefault(ctx context.Context, ownerAccountID string, ownerUID int64, videoRef string, now int64) (favoriteID int64, added bool, err error)
}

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

type StoreOutputs struct {
	Repository   Repository
	DefaultVideo DefaultVideoFavoriter
}

func BindRepository(in StoreInputs) (out StoreOutputs, err error) {
	st := store.New(in.Database, in.Transactions, store.Dependencies{
		Videos:    in.Videos,
		Cards:     in.Cards,
		Accounts:  in.Accounts,
		Privacy:   in.Privacy,
		Following: in.Following,
		Blocking:  in.Blocking,
	})
	return StoreOutputs{Repository: st, DefaultVideo: st}, nil
}
