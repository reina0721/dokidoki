package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	DanmakuCollection        = "danmakus"
	RemovedDanmakuCollection = "removed-danmakus"
	DanmakuUpvotesCollection = "danmaku-upvotes"
	MaskSegmentsCollection   = "danmaku-mask-segments"
)

func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "danmaku",
		Order:    140,
		Suborder: 0,
		Collections: []datastore.CollectionSpec{
			{
				Name:       DanmakuCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "danmakuId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("danmakuId")},
						Unique: true,
					},
					{
						Name: "videoUuid_timeSeconds_createdAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("videoUuid"),
							datastore.AscKey("timeSeconds"),
							datastore.AscKey("createdAt"),
						},
					},
					{
						Name: "videoUuid_partId_timeSeconds_createdAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("videoUuid"),
							datastore.AscKey("partId"),
							datastore.AscKey("timeSeconds"),
							datastore.AscKey("createdAt"),
						},
					},
					{
						Name: "videoUuid_partId_dayKey_timeSeconds",
						Keys: []datastore.IndexKey{
							datastore.AscKey("videoUuid"),
							datastore.AscKey("partId"),
							datastore.AscKey("dayKey"),
							datastore.AscKey("timeSeconds"),
						},
					},
					{
						Name: "videoUuid_partId_pool_timeSeconds",
						Keys: []datastore.IndexKey{
							datastore.AscKey("videoUuid"),
							datastore.AscKey("partId"),
							datastore.AscKey("pool"),
							datastore.AscKey("timeSeconds"),
						},
					},
					{
						Name: "videoUuid_partId_pool_accountId",
						Keys: []datastore.IndexKey{
							datastore.AscKey("videoUuid"),
							datastore.AscKey("partId"),
							datastore.AscKey("pool"),
							datastore.AscKey("accountId"),
						},
					},
				},
			},
			{
				Name:       RemovedDanmakuCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "danmakuId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("danmakuId")},
						Unique: true,
					},
					{
						Name: "videoUuid_removedAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("videoUuid"),
							datastore.AscKey("removedAt"),
						},
					},
				},
			},
			{
				Name:       DanmakuUpvotesCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name: "danmakuId_accountId_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("danmakuId"),
							datastore.AscKey("accountId"),
						},
						Unique: true,
					},
					{
						Name: "accountId_createdAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("createdAt"),
						},
					},
				},
			},
			{
				Name:       MaskSegmentsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name: "videoUuid_partId_segmentIndex_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("videoUuid"),
							datastore.AscKey("partId"),
							datastore.AscKey("segmentIndex"),
						},
						Unique: true,
					},
					{
						Name: "videoUuid_partId_startMs_endMs",
						Keys: []datastore.IndexKey{
							datastore.AscKey("videoUuid"),
							datastore.AscKey("partId"),
							datastore.AscKey("startMs"),
							datastore.AscKey("endMs"),
						},
					},
				},
			},
		},
	}
}
