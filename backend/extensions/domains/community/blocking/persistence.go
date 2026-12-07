package blocking

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type Connection = docconn.Connection
type AccountDirectory = store.AccountDirectory
type ProfileCards = store.ProfileCards
type TagCards = store.TagCards
type MutualUnfollower = store.MutualUnfollower

type CacheInputs struct {
	HotCache hotcache.Factory
}

func BindCache(in CacheInputs) (result api.PolicyCache, err error) {
	return store.NewPolicyCache(in.HotCache)
}

type StoreInputs struct {
	Connection   Connection
	Transactions transaction.Transactor
	Accounts     AccountDirectory
	Profiles     ProfileCards
	Tags         TagCards
	Unfollow     MutualUnfollower
	Cache        api.PolicyCache
	Observer     telemetry.Observer
}

func BindStore(in StoreInputs) (result api.Store, err error) {
	return &store.BlockStore{
		DB:       in.Connection,
		Tx:       in.Transactions,
		Accounts: in.Accounts,
		Profiles: in.Profiles,
		Tags:     in.Tags,
		Unfollow: in.Unfollow,
		Cache:    in.Cache,
		Observer: in.Observer,
	}, nil
}

type ContentPolicyInputs struct {
	Connection Connection
	Cache      api.PolicyCache
	Observer   telemetry.Observer
}

func BindContentPolicy(in ContentPolicyInputs) (policy api.ContentPolicy, err error) {
	return store.Visibility{DB: in.Connection, Cache: in.Cache, Observer: in.Observer}, nil
}

type RelationsInputs struct {
	Connection Connection
}

func BindRelations(in RelationsInputs) (result api.Relations, err error) {
	return store.Visibility{DB: in.Connection}, nil
}
