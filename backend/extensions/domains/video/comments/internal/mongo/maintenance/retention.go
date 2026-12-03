package maintenance

import (
	"context"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"go.mongodb.org/mongo-driver/v2/bson"
	"time"
)

type Counter interface {
	CountMongoView(context.Context, string, bson.M) ([]port.Tally, error)
}

func Retention(reader Counter) port.Retention {
	return port.Retention{ID: "comments", Version: 1, Count: func(ctx context.Context, asOf time.Time) ([]port.Tally, error) {
		return reader.CountMongoView(ctx, "retention-comments-archive", bson.M{"records": true, "numericVideoId": "$numericVideoId", "numericFloor": "$numericFloor", "operatorPresent": "$operatorPresent", "operatorUidNumeric": "$operatorUidNumeric", "routePresent": "$routePresent", "contentPresent": "$contentPresent"})
	}}
}
