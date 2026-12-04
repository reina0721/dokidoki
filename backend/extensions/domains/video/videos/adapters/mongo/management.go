package mongo

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/mongo/posting"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/mongo/video"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Indexes = persistence.Indexes
type SetupSink interface{ AddSetup(Setup) error }

type SetupInputs struct {
	Setups  SetupSink
	Indexes Indexes
}

func RegisterSetup(in SetupInputs) error {
	indexes := in.Indexes

	return in.Setups.AddSetup(Setup{ID: "video-management", Order: 50, Ensure: func(ctx context.Context, db *mongo.Database) error {
		return persistence.EnsureIndexes(ctx, db, indexes)
	}})
}

type Documents = persistence.Documents

func RegisterSubject(database Database) (result api.PostingAuthor, bindErr error) {
	return posting.Authors{DB: database}, nil
}

func BindRecords(database Database) (result api.Records, err error) {
	return persistence.Writer{DB: database}, nil
}
func BindAuthoritative(database Database) (result api.AuthoritativeIndex, err error) {
	return persistence.Writer{DB: database}, nil
}
