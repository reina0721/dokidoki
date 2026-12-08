package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID: "assets",
		Collections: []datastore.CollectionSpec{
			{
				Name: reservations,
				Indexes: []datastore.IndexSpec{
					{
						Name: "status_createdAt",
						Keys: []datastore.IndexKey{{Field: "status"}, {Field: "createdAt"}},
					},
					{
						Name: "expiresAt",
						Keys: []datastore.IndexKey{{Field: "expiresAt"}},
					},
					{
						Name: "owner_purpose",
						Keys: []datastore.IndexKey{{Field: "owner"}, {Field: "purpose"}},
					},
				},
			},
			{
				Name: references,
				Indexes: []datastore.IndexSpec{
					{
						Name: "owner_purpose",
						Keys: []datastore.IndexKey{{Field: "owner"}, {Field: "purpose"}},
					},
					{
						Name: "entityStage",
						Keys: []datastore.IndexKey{{Field: "entityStage"}},
					},
				},
			},
			{
				Name: assetMetadataCol,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "assetKey",
						Keys:   []datastore.IndexKey{{Field: "assetKey"}},
						Unique: true,
					},
					{
						Name: "owner_purpose",
						Keys: []datastore.IndexKey{{Field: "owner"}, {Field: "purpose"}},
					},
				},
			},
			{
				Name: multipartSessionsCol,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "uploadId",
						Keys:   []datastore.IndexKey{{Field: "uploadId"}},
						Unique: true,
					},
					{
						Name: "owner_status",
						Keys: []datastore.IndexKey{{Field: "owner"}, {Field: "status"}},
					},
					{
						Name: "expiresAt",
						Keys: []datastore.IndexKey{{Field: "expiresAt"}},
					},
				},
			},
			{
				Name: orphanCandidatesCol,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "objectKey",
						Keys:   []datastore.IndexKey{{Field: "objectKey"}},
						Unique: true,
					},
					{
						Name: "round_firstSeenAt",
						Keys: []datastore.IndexKey{{Field: "round"}, {Field: "firstSeenAt"}},
					},
				},
			},
			{
				Name: orphanGCLedgerCol,
				Indexes: []datastore.IndexSpec{
					{
						Name: "objectKey_recordedAt",
						Keys: []datastore.IndexKey{{Field: "objectKey"}, {Field: "recordedAt"}},
					},
					{
						Name: "recordedAt",
						Keys: []datastore.IndexKey{{Field: "recordedAt"}},
					},
				},
			},
		},
	}
}
