package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

// Schema declares all collections and indexes owned by the comments domain.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		SequencePrefixes: []string{"video-comment:", "comment:"},
		ID:               "video-comment",
		Order:            90,
		Suborder:         0,
		Collections: []datastore.CollectionSpec{
			{
				Name: "video-comments",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "commentId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("commentId")},
						Unique: true,
					},
					{
						Name: "videoUuid_1_createdAt_1",
						Keys: []datastore.IndexKey{datastore.AscKey("videoUuid"), datastore.AscKey("createdAt")},
					},
					{
						Name:   "videoUuid_1_floor_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("videoUuid"), datastore.AscKey("floor")},
						Unique: true,
						PartialFilter: datastore.And(
							datastore.Gt("videoUuid", ""),
							datastore.Gt("floor", int64(0)),
						),
					},
					{
						Name:   "targetType_1_targetId_1_floor_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("targetType"), datastore.AscKey("targetId"), datastore.AscKey("floor")},
						Unique: true,
						PartialFilter: datastore.And(
							datastore.Gt("targetType", ""),
							datastore.Gt("targetId", ""),
							datastore.Gt("floor", int64(0)),
						),
					},
					{
						Name: "targetType_1_targetId_1_rootCommentId_1_pinned_-1_hotScore_-1_commentId_-1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("targetType"),
							datastore.AscKey("targetId"),
							datastore.AscKey("rootCommentId"),
							datastore.DescKey("pinned"),
							datastore.DescKey("hotScore"),
							datastore.DescKey("commentId"),
						},
					},
					{
						Name: "targetType_1_targetId_1_rootCommentId_1_createdAt_-1_commentId_-1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("targetType"),
							datastore.AscKey("targetId"),
							datastore.AscKey("rootCommentId"),
							datastore.DescKey("createdAt"),
							datastore.DescKey("commentId"),
						},
					},
					{
						Name: "rootCommentId_1_createdAt_1_commentId_1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("rootCommentId"),
							datastore.AscKey("createdAt"),
							datastore.AscKey("commentId"),
						},
					},
					{
						Name: "targetType_1_targetId_1_isTargetAuthor_1_rootCommentId_1_createdAt_-1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("targetType"),
							datastore.AscKey("targetId"),
							datastore.AscKey("isTargetAuthor"),
							datastore.AscKey("rootCommentId"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "targetType_1_targetId_1_paragraphHash_1_rootCommentId_1_createdAt_-1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("targetType"),
							datastore.AscKey("targetId"),
							datastore.AscKey("paragraphHash"),
							datastore.AscKey("rootCommentId"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "targetType_1_targetId_1_blockId_1_rootCommentId_1_createdAt_-1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("targetType"),
							datastore.AscKey("targetId"),
							datastore.AscKey("blockId"),
							datastore.AscKey("rootCommentId"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "targetType_1_targetId_1_moderationStatus_1_createdAt_-1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("targetType"),
							datastore.AscKey("targetId"),
							datastore.AscKey("moderationStatus"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "accountId_1_createdAt_-1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
			{
				Name: "removed-video-comments",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "commentId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("commentId")},
						Unique: true,
					},
				},
			},
			{
				Name: "video-comment-votes",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "commentId_1_accountId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("commentId"), datastore.AscKey("accountId")},
						Unique: true,
					},
					{
						Name: "commentId_1_direction_1",
						Keys: []datastore.IndexKey{datastore.AscKey("commentId"), datastore.AscKey("direction")},
					},
				},
			},
		},
	}
}
