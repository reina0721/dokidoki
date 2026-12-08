package store

import "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"

func historyCollections() []datastore.CollectionSpec {
	return []datastore.CollectionSpec{
		{
			Name:       "video-watch-records",
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{
					Name: "history_watch_day_unique",
					Keys: []datastore.IndexKey{
						datastore.AscKey("accountId"),
						datastore.AscKey("videoId"),
						datastore.AscKey("watchDay"),
					},
					Unique: true,
				},
			},
		},
		{
			Name:       "browsing-histories",
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{
					Name: "history_entry_unique",
					Keys: []datastore.IndexKey{
						datastore.AscKey("accountId"),
						datastore.AscKey("targetType"),
						datastore.AscKey("targetId"),
					},
					Unique: true,
				},
				{
					Name: "history_account_type_updated_desc",
					Keys: []datastore.IndexKey{
						datastore.AscKey("accountId"),
						datastore.AscKey("targetType"),
						datastore.DescKey("updatedAt"),
					},
				},
				{
					Name: "history_account_updated_target",
					Keys: []datastore.IndexKey{
						datastore.AscKey("accountId"),
						datastore.DescKey("updatedAt"),
						datastore.AscKey("targetId"),
					},
				},
			},
		},
		{
			Name:       collectionPlaybackProgress,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{
					Name: "playback_progress_account_video_unique",
					Keys: []datastore.IndexKey{
						datastore.AscKey("accountId"),
						datastore.AscKey("videoUuid"),
					},
					Unique: true,
				},
				{
					Name: "playback_progress_account_updated_desc",
					Keys: []datastore.IndexKey{
						datastore.AscKey("accountId"),
						datastore.DescKey("updatedAt"),
					},
				},
			},
		},
		{
			Name:       collectionWatchLater,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{
					Name: "watch_later_account_target_unique",
					Keys: []datastore.IndexKey{
						datastore.AscKey("accountId"),
						datastore.AscKey("targetType"),
						datastore.AscKey("targetId"),
					},
					Unique: true,
				},
				{
					Name: "watch_later_account_position_asc",
					Keys: []datastore.IndexKey{
						datastore.AscKey("accountId"),
						datastore.AscKey("position"),
					},
				},
				{
					Name: "watch_later_account_added_desc",
					Keys: []datastore.IndexKey{
						datastore.AscKey("accountId"),
						datastore.DescKey("addedAt"),
					},
				},
			},
		},
		{
			Name:       collectionConsumptionProgress,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{
					Name: "consumption_progress_account_target_unique",
					Keys: []datastore.IndexKey{
						datastore.AscKey("accountId"),
						datastore.AscKey("targetType"),
						datastore.AscKey("targetId"),
					},
					Unique: true,
				},
				{
					Name: "consumption_progress_account_updated_desc",
					Keys: []datastore.IndexKey{
						datastore.AscKey("accountId"),
						datastore.DescKey("updatedAt"),
					},
				},
				{
					Name: "consumption_progress_account_type_updated_desc",
					Keys: []datastore.IndexKey{
						datastore.AscKey("accountId"),
						datastore.AscKey("targetType"),
						datastore.DescKey("updatedAt"),
					},
				},
			},
		},
	}
}
