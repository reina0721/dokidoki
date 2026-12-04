package mongo

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/mongo/feed"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type FeedSource interface{ FeedVideoSourceV1() string }

type Database interface{ Database() *mongo.Database }

func BindFeedSource(db Database) (result FeedSource, err error) {
	if db == nil {
		return nil, errors.New("missing video projection source")
	}
	return feed.Source{}, nil
}

type Setup = struct {
	ID       string
	Order    int
	Suborder int
	Ensure   func(context.Context, *mongo.Database) error
}
type FeedSetupInputs struct {
	Setups  interface{ AddSetup(Setup) error }
	Exports feed.Exports
}

func RegisterFeedSetup(in FeedSetupInputs) error {
	return in.Setups.AddSetup(Setup{ID: "videos.feed-v1", Order: 61, Ensure: func(ctx context.Context, db *mongo.Database) error { return feed.Ensure(ctx, db, in.Exports) }})
}
