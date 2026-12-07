// Package maintenance contains domains.transcode's read-only index inspection plans.
package maintenance

import (
	"context"

	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type inspector interface {
	InspectMongo(context.Context, []docconn.IndexPlan) ([]port.Finding, error)
}

func Inspection(conn docconn.Connection) port.Inspection {
	return inspection(docconn.NewReader(conn))
}

func inspection(reader inspector) port.Inspection {
	return port.Inspection{
		ID:      "transcode",
		Version: 1,
		Inspect: func(ctx context.Context) ([]port.Finding, error) {
			return reader.InspectMongo(ctx, []docconn.IndexPlan{
				{ID: "transcode.job-id", Collection: "video-transcode-jobs", Keys: bson.D{{Key: "jobId", Value: 1}}, Unique: true},
				{ID: "transcode.job-video-part", Collection: "video-transcode-jobs", Keys: bson.D{{Key: "videoUuid", Value: 1}, {Key: "partId", Value: 1}, {Key: "createdAt", Value: -1}}},
				{ID: "transcode.renditions-unique", Collection: "video-renditions", Keys: bson.D{{Key: "videoUuid", Value: 1}, {Key: "partId", Value: 1}}, Unique: true},
			})
		},
	}
}
