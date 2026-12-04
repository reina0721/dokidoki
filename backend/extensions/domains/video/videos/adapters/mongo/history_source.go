package mongo

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/mongo/history"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type HistorySource interface{ HistoryVideoSourceV1() string }

func BindHistorySource(db Database) (result HistorySource, err error) {
	if db == nil {
		return nil, errors.New("missing video history source")
	}
	return history.Source{}, nil
}

type HistorySetupInputs struct {
	Setups interface{ AddSetup(Setup) error }
	Views  history.Views
}

func RegisterHistorySetup(in HistorySetupInputs) error {
	return in.Setups.AddSetup(Setup{ID: "videos.history-v1", Order: 62, Ensure: func(ctx context.Context, db *mongo.Database) error { return history.Ensure(ctx, db, in.Views) }})
}
