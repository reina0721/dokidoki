package blocking

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/store"
)

type AccountDirectory = store.AccountDirectory
type ProfileCards = store.ProfileCards
type TagCards = store.TagCards
type TagResolver = store.TagResolver
type MutualUnfollower = store.MutualUnfollower

type CacheInputs struct {
	HotCache hotcache.Factory
}

func BindCache(in CacheInputs) (result api.PolicyCache, err error) {
	return store.NewPolicyCache(in.HotCache)
}

type StoreInputs struct {
	Store       datastore.Store
	Accounts    AccountDirectory
	Profiles    ProfileCards
	Tags        TagCards
	TagResolver TagResolver
	Unfollow    MutualUnfollower
	Cache       api.PolicyCache
	Observer    telemetry.Observer
}

func BindStore(in StoreInputs) (result api.Store, err error) {
	return &store.BlockStore{
		Store:       in.Store,
		Accounts:    in.Accounts,
		Profiles:    in.Profiles,
		Tags:        in.Tags,
		TagResolver: in.TagResolver,
		Unfollow:    in.Unfollow,
		Cache:       in.Cache,
		Observer:    in.Observer,
	}, nil
}

type ContentPolicyInputs struct {
	Store       datastore.Store
	TagResolver TagResolver
	Cache       api.PolicyCache
	Observer    telemetry.Observer
}

func BindContentPolicy(in ContentPolicyInputs) (policy api.ContentPolicy, err error) {
	return store.Visibility{
		Store:       in.Store,
		TagResolver: in.TagResolver,
		Cache:       in.Cache,
		Observer:    in.Observer,
	}, nil
}

type RelationsInputs struct {
	Store datastore.Store
}

func BindRelations(in RelationsInputs) (result api.Relations, err error) {
	return store.Visibility{Store: in.Store}, nil
}
