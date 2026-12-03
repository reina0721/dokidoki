package api

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/naturalkey"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type StableKeys struct{}

func (StableKeys) StableDocumentID(parts ...string) bson.ObjectID {
	return bson.ObjectID(naturalkey.Digest12(parts...))
}
