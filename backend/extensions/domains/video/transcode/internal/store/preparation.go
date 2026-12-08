package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	collectionJobs       = "video-transcode-jobs"
	collectionRenditions = "video-renditions"
)

// Schema declares collection indexes owned exclusively by domains.transcode.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "transcode",
		Order:    85,
		Suborder: 0,
		Collections: []datastore.CollectionSpec{
			{
				Name:       collectionJobs,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "jobId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("jobId")},
						Unique: true,
					},
					{
						Name: "videoUuid_partId_createdAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("videoUuid"),
							datastore.AscKey("partId"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
			{
				Name:       collectionRenditions,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name: "videoUuid_partId_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("videoUuid"),
							datastore.AscKey("partId"),
						},
						Unique: true,
					},
				},
			},
		},
	}
}
