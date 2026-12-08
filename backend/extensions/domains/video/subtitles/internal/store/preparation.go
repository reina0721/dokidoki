package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	collectionSubtitles   = "video-subtitles"
	collectionSubmissions = "video-subtitle-submissions"
)

// Schema declares collection indexes owned exclusively by domains.subtitles.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "subtitles",
		Order:    86,
		Suborder: 0,
		Collections: []datastore.CollectionSpec{
			{
				Name:       collectionSubtitles,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "subtitleId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("subtitleId")},
						Unique: true,
					},
					{
						Name: "videoUuid_partId_language",
						Keys: []datastore.IndexKey{
							datastore.AscKey("videoUuid"),
							datastore.AscKey("partId"),
							datastore.AscKey("language"),
						},
					},
				},
			},
			{
				Name:       collectionSubmissions,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "submissionId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("submissionId")},
						Unique: true,
					},
					{
						Name: "videoUuid_status_createdAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("videoUuid"),
							datastore.AscKey("status"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
		},
	}
}
