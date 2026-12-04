package votes

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type StoreInputs struct {
	Connection dbconn.Connection
	Resolver   store.VideoResolver
}

type StoreOutputs struct {
	Store   api.Store
	Summary api.Summary
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	s := &store.VoteStore{DB: in.Connection, Resolver: in.Resolver}
	return StoreOutputs{Store: s, Summary: s}, nil
}
