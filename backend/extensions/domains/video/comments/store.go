package comments

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/store"
)

type StoreInputs struct {
	Store              datastore.Store
	Targets            api.TargetRegistry
	Resolver           store.VideoResolver
	Profiles           store.ProfileCards
	UsernameLookup     store.UsernameLookup
	InteractionPrivacy store.InteractionPrivacyReader
	Blocking           store.ContentPolicy
	Relations          store.BlockRelations
	Following          store.FollowingChecker
	Mutual             store.MutualChecker
	AssetRefs          store.AssetReferences
	Stickers           store.StickerValidator
	Badges             store.BadgeReader
	Decorations        store.DecorationReader
	Observer           telemetry.Observer
}

func BindStore(in StoreInputs) (result api.Store, err error) {
	return &store.CommentStore{
		Store:              in.Store,
		Targets:            in.Targets,
		Resolver:           in.Resolver,
		Profiles:           in.Profiles,
		UsernameLookup:     in.UsernameLookup,
		InteractionPrivacy: in.InteractionPrivacy,
		Blocking:           in.Blocking,
		Relations:          in.Relations,
		Following:          in.Following,
		Mutual:             in.Mutual,
		AssetRefs:          in.AssetRefs,
		Stickers:           in.Stickers,
		Badges:             in.Badges,
		Decorations:        in.Decorations,
		Observer:           in.Observer,
	}, nil
}
