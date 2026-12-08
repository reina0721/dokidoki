package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

// Schema declares all collections, indexes, and sequence seed logic owned by the videos domain.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		SequencePrefixes: []string{"video"},
		ID:               "video-management",
		Order:            50,
		Suborder:         0,
		Collections: []datastore.CollectionSpec{
			{
				Name: "videos",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "videoUuid_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("videoUuid")},
						Unique: true,
					},
					{
						Name:          "videoId_partial_unique",
						Keys:          []datastore.IndexKey{datastore.AscKey("videoId")},
						Unique:        true,
						PartialFilter: datastore.Gt("videoId", int64(0)),
					},
					{
						Name: "videos_status_visibility_partition_sub_upload",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("visibility"),
							datastore.AscKey("partition"),
							datastore.AscKey("subPartition"),
							datastore.DescKey("uploadDate"),
						},
					},
					{
						Name: "pendingReview_1_uploadDate_1_videoId_1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("pendingReview"),
							datastore.AscKey("uploadDate"),
							datastore.AscKey("videoId"),
						},
					},
					{
						Name: "uploaderUUID_1_pendingReview_1_uploadDate_1_videoId_1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("uploaderUUID"),
							datastore.AscKey("pendingReview"),
							datastore.AscKey("uploadDate"),
							datastore.AscKey("videoId"),
						},
					},
					{
						Name: "pendingReview_1_watchedCount_1_videoId_1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("pendingReview"),
							datastore.AscKey("watchedCount"),
							datastore.AscKey("videoId"),
						},
					},
					{
						Name: "pendingReview_1_editDateTime_1_videoUuid_1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("pendingReview"),
							datastore.AscKey("editDateTime"),
							datastore.AscKey("videoUuid"),
						},
					},
					{
						Name: "pendingReview_1_tagIds_1_uploadDate_1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("pendingReview"),
							datastore.AscKey("tagIds"),
							datastore.AscKey("uploadDate"),
						},
					},
					{
						Name: "status_1_scheduledPublishAt_1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("scheduledPublishAt"),
						},
					},
					{
						Name: "format_1_expiresAt_1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("format"),
							datastore.AscKey("expiresAt"),
						},
					},
					{
						Name: "format_1_status_1_visibility_1_uploadDate_1_videoId_1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("format"),
							datastore.AscKey("status"),
							datastore.AscKey("visibility"),
							datastore.AscKey("uploadDate"),
							datastore.AscKey("videoId"),
						},
					},
					{
						Name: "acceptedParticipantUids_1_status_1_uploadDate_1_videoId_1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("acceptedParticipantUids"),
							datastore.AscKey("status"),
							datastore.AscKey("uploadDate"),
							datastore.AscKey("videoId"),
						},
					},
					{
						Name: "acceptedParticipantAccountIds_1_status_1_uploadDate_1_videoId_1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("acceptedParticipantAccountIds"),
							datastore.AscKey("status"),
							datastore.AscKey("uploadDate"),
							datastore.AscKey("videoId"),
						},
					},
					{
						Name: "collaborators.accountId_1_editDateTime_1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("collaborators.accountId"),
							datastore.AscKey("editDateTime"),
						},
					},
				},
			},
			{
				Name: "removed-videos",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "videoUuid_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("videoUuid")},
						Unique: true,
					},
					{
						Name:          "videoId_partial_unique",
						Keys:          []datastore.IndexKey{datastore.AscKey("videoId")},
						Unique:        true,
						PartialFilter: datastore.Gt("videoId", int64(0)),
					},
				},
			},
			{
				Name: "video-heatmaps",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "videoUuid_partId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("videoUuid"), datastore.AscKey("partId")},
						Unique: true,
					},
				},
			},
		},
		Seed: func(ctx context.Context, st datastore.Store) error {
			var highest int64
			for _, name := range []string{"videos", "removed-videos"} {
				var last struct {
					ID int64 `store:"videoId"`
				}
				err := st.Collection(name).FindOne(
					ctx,
					datastore.Gt("videoId", int64(0)),
					datastore.FindOneOptions{
						Sort:       []datastore.SortField{datastore.Desc("videoId")},
						Projection: []string{"videoId"},
					},
					&last,
				)
				if err != nil && !errors.Is(err, datastore.ErrNotFound) {
					return err
				}
				if last.ID > highest {
					highest = last.ID
				}
			}
			_, err := st.EnsureSequenceAtLeast(ctx, "video", highest)
			return err
		},
	}
}
