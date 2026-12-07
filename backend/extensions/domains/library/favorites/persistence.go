package favorites

import (
	"context"
	"io"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type VideoResolver = store.VideoResolver
type VideoCards = store.VideoCards
type WorkLookup = store.WorkLookup
type AccountDirectory = store.AccountDirectory
type Privacy = store.Privacy
type Following = store.Following
type BlockRelations = store.BlockRelations
type AssetReferences = store.AssetReferences

type DefaultVideoFavoriter interface {
	AddVideoToDefault(ctx context.Context, ownerAccountID string, ownerUID int64, videoRef string, now int64) (favoriteID int64, added bool, err error)
}

type StoreInputs struct {
	Database     docconn.Connection
	Transactions transaction.Transactor
	Videos       VideoResolver
	Cards        VideoCards
	Works        WorkLookup
	Accounts     AccountDirectory
	Privacy      Privacy
	Following    Following
	Blocking     BlockRelations
	References   AssetReferences
	RuntimeCfg   runtimecfg.Reader
	Random       io.Reader
}

type StoreOutputs struct {
	Repository   Repository
	DefaultVideo DefaultVideoFavoriter
}

func BindRepository(in StoreInputs) (out StoreOutputs, err error) {
	st := store.New(in.Database, in.Transactions, store.Dependencies{
		Videos:     in.Videos,
		Cards:      in.Cards,
		Works:      in.Works,
		Accounts:   in.Accounts,
		Privacy:    in.Privacy,
		Following:  in.Following,
		Blocking:   in.Blocking,
		References: in.References,
		RuntimeCfg: in.RuntimeCfg,
		Random:     in.Random,
	})
	return StoreOutputs{Repository: st, DefaultVideo: st}, nil
}
