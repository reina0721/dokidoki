package moments

import (
	"io"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moments/api"
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/community/moments/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moments/internal/visibility"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type AssetReferences = persistence.AssetReferences
type StoreAssetMetadataReader = persistence.AssetMetadataReader
type Following = visibility.Following
type Mutual = visibility.Mutual
type FeedGroups = visibility.FeedGroups
type BlockRelations = visibility.BlockRelations

type StoreInputs struct {
	Connection   docconn.Connection
	Transactions transaction.Transactor
	Clock        clock.Source
	Random       io.Reader
	References   AssetReferences
	AssetMeta    StoreAssetMetadataReader
	Following    Following
	Mutual       Mutual
	FeedGroups   FeedGroups
	Blocking     BlockRelations
}

type StoreOutputs struct {
	Store      api.Store
	AuthorFeed api.MomentAuthorFeed
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	st := &persistence.MomentStore{
		DB:         in.Connection,
		Tx:         in.Transactions,
		Clock:      in.Clock,
		Random:     in.Random,
		References: in.References,
		AssetMeta:  in.AssetMeta,
		Visibility: visibility.Checker{
			Following:  in.Following,
			Mutual:     in.Mutual,
			FeedGroups: in.FeedGroups,
			Blocking:   in.Blocking,
		},
	}
	return StoreOutputs{
		Store:      st,
		AuthorFeed: st,
	}, nil
}
