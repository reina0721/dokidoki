package videos

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/identifier"
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type StoreInputs struct {
	Connection   dbconn.Connection
	Transactions transaction.Transactor
	Clock        clock.Source
	References   persistence.AssetReferences
	Index        persistence.SearchWriter
	Intents      PublicationIntents
	Tags         persistence.TagTerms
	HotCache     hotcache.Factory
}

type StoreOutputs struct {
	Store    api.Store
	Resolver api.Resolver
	Cards    api.Cards
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	s := &persistence.VideoStore{
		DB:         in.Connection,
		Tx:         in.Transactions,
		Clock:      in.Clock,
		References: in.References,
		Index:      in.Index,
		Intents:    in.Intents,
		Tags:       in.Tags,
		JumpPolicy: identifier.NewJumpTable(),
	}
	if err := s.InitCache(in.HotCache); err != nil {
		return StoreOutputs{}, err
	}
	return StoreOutputs{Store: s, Resolver: s, Cards: s}, nil
}
