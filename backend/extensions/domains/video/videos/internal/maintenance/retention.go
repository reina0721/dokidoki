package maintenance

import (
	"context"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"time"
)

func Retention(conn docconn.Connection) port.Retention {
	reader := docconn.NewReader(conn)
	return port.Retention{ID: "videos", Version: 1, Count: func(ctx context.Context, asOf time.Time) ([]port.Tally, error) {
		return reader.CountMongoView(ctx, "retention-videos-archive", bson.M{"records": true, "numericId": "$numericId", "operatorPresent": "$operatorPresent", "operatorUidNumeric": "$operatorUidNumeric", "editTimeNumeric": "$editTimeNumeric", "contentPresent": "$contentPresent"})
	}}
}
