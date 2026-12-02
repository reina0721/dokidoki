package comments

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/persistence"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Preparation = struct {
	ID       string
	Order    int
	Suborder int
	Ensure   func(context.Context, *mongo.Database) error
}
type SetupSink interface{ AddSetup(Preparation) error }
type Indexes = persistence.Indexes

func RegisterSetup(out SetupSink, indexes Indexes) error {
	return out.AddSetup(Preparation{ID: "video-comment", Order: 90, Ensure: func(ctx context.Context, db *mongo.Database) error { return persistence.Ensure(ctx, db, indexes) }})
}
