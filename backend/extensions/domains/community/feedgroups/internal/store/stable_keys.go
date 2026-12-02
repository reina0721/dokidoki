package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/naturalkey"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type StableKeys = naturalkey.Provider[bson.ObjectID]
