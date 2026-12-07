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
	return port.Retention{ID: "accounts", Version: 1, Count: func(ctx context.Context, asOf time.Time) ([]port.Tally, error) {
		return reader.CountMongoView(ctx, "retention-accounts-auth", bson.M{"records": true, "tokenPresent": "$tokenPresent", "passwordDigestPresent": "$passwordDigestPresent", "bootstrapHintPresent": "$bootstrapHintPresent", "passwordHintPresent": "$passwordHintPresent", "factorConfigured": "$factorConfigured"})
	}}
}
