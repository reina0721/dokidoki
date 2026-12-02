// Package api declares the native MongoDB facets for persistence adapters.
package api

import (
	"github.com/reina0721/dokidoki/backend/extensions/system/mongo/internal/setup"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// Database publishes a handle only after the primary ping and all preparations succeed.
type Database interface{ Database() *mongo.Database }

type Setup = setup.Entry
type Setups interface{ AddSetup(Setup) error }
