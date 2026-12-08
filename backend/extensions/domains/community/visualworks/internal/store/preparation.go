package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	colVisualWorks        = "visual-works"
	colRemovedVisualWorks = "removed-visual-works"
	colMangaSeries        = "manga-series"
)

// Schema returns the datastore.schemas@1 specification registering all visualworks collections and indexes.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "visualworks",
		Order:    58,
		Suborder: 1,
		Collections: []datastore.CollectionSpec{
			{
				Name: colVisualWorks,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "workId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("workId")},
						Unique: true,
					},
					{
						Name: "status_visibility_kind_createdAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("visibility"),
							datastore.AscKey("kind"),
							datastore.DescKey("createdAt"),
							datastore.DescKey("workId"),
						},
					},
					{
						Name: "status_visibility_sensitivity_aigc_createdAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("visibility"),
							datastore.AscKey("sensitivityRating"),
							datastore.AscKey("aigcDeclaration"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "status_visibility_popular_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("visibility"),
							datastore.DescKey("likeCount"),
							datastore.DescKey("viewCount"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "author_status_createdAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("authorAccountId"),
							datastore.AscKey("status"),
							datastore.DescKey("createdAt"),
							datastore.DescKey("workId"),
						},
					},
					{
						Name: "authorUid_status_createdAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("authorUid"),
							datastore.AscKey("status"),
							datastore.DescKey("createdAt"),
							datastore.DescKey("workId"),
						},
					},
					{
						Name: "series_chapter_order_asc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("seriesId"),
							datastore.AscKey("status"),
							datastore.AscKey("volumeNumber"),
							datastore.AscKey("chapterNumber"),
							datastore.AscKey("createdAt"),
							datastore.AscKey("workId"),
						},
					},
					{
						Name: "tags_status_visibility_createdAt_desc",
						Keys: []datastore.IndexKey{
							datastore.MultikeyKey("tagIds"),
							datastore.AscKey("status"),
							datastore.AscKey("visibility"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "colors_status_visibility_createdAt_desc",
						Keys: []datastore.IndexKey{
							datastore.MultikeyKey("dominantColors"),
							datastore.AscKey("status"),
							datastore.AscKey("visibility"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
			{
				Name: colRemovedVisualWorks,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "workId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("workId")},
						Unique: true,
					},
				},
			},
			{
				Name: colMangaSeries,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "seriesId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("seriesId")},
						Unique: true,
					},
					{
						Name: "author_updatedAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("authorAccountId"),
							datastore.DescKey("updatedAt"),
							datastore.DescKey("seriesId"),
						},
					},
					{
						Name: "authorUid_updatedAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("authorUid"),
							datastore.DescKey("updatedAt"),
							datastore.DescKey("seriesId"),
						},
					},
					{
						Name: "status_sensitivity_updatedAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("sensitivityRating"),
							datastore.DescKey("updatedAt"),
						},
					},
					{
						Name: "tags_updatedAt_desc",
						Keys: []datastore.IndexKey{
							datastore.MultikeyKey("tagIds"),
							datastore.DescKey("updatedAt"),
						},
					},
				},
			},
		},
	}
}
