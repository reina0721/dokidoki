// Package maintenance contains domains.subtitles' read-only index inspection plans.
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
		ID:      "subtitles",
		Version: 1,
		Inspect: func(ctx context.Context) ([]port.Finding, error) {
			return reader.InspectMongo(ctx, []docconn.IndexPlan{
				{ID: "subtitles.id", Collection: "video-subtitles", Keys: bson.D{{Key: "subtitleId", Value: 1}}, Unique: true},
				{ID: "subtitles.video-part-lang", Collection: "video-subtitles", Keys: bson.D{{Key: "videoUuid", Value: 1}, {Key: "partId", Value: 1}, {Key: "language", Value: 1}}},
				{ID: "subtitles.submission-id", Collection: "video-subtitle-submissions", Keys: bson.D{{Key: "submissionId", Value: 1}}, Unique: true},
				{ID: "subtitles.submission-queue", Collection: "video-subtitle-submissions", Keys: bson.D{{Key: "videoUuid", Value: 1}, {Key: "status", Value: 1}, {Key: "createdAt", Value: -1}}},
			})
		},
	}
}
