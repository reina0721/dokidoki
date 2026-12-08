package votes

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/store"
)

type StoreInputs struct {
	Store     datastore.Store
	Resolver  store.VideoResolver
	Relations store.BlockRelations
	HotCache  hotcache.Factory
}

type StoreOutputs struct {
	Store   api.Store
	Summary api.Summary
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	s, err := store.NewVoteStore(in.Store, in.Resolver, in.Relations, in.HotCache)
	if err != nil {
		return StoreOutputs{}, err
	}
	return StoreOutputs{Store: s, Summary: s}, nil
}

type RepairSink interface{ AddRepair(port.Repair) error }

type RepairInputs struct {
	Store datastore.Store
	Out   RepairSink
}

func RegisterRepair(in RepairInputs) error {
	r, err := maintenance.Repair(in.Store)
	if err != nil {
		return err
	}
	return in.Out.AddRepair(r)
}
