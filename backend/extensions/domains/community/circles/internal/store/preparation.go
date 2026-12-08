// Package store implements engine-agnostic datastore persistence, schema declaration,
// and asset-use scanning for domains.circles.
package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	circlesCollection           = "circles"
	circleMembersCollection     = "circle-members"
	circleJoinRequestCollection = "circle-join-requests"
	circleInvitesCollection     = "circle-invites"
	circleFlairsCollection      = "circle-flairs"
	circlePostsCollection       = "circle-posts"
	removedPostsCollection      = "removed-circle-posts"
	circleBansCollection        = "circle-bans"
	circleModLogsCollection     = "circle-mod-logs"
	circleCheckinsCollection    = "circle-checkins"
)

// Schema declares collections and indexes exclusively owned by domains.circles.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "circles",
		Order:    25,
		Suborder: 4,
		Collections: []datastore.CollectionSpec{
			{
				Name:       circlesCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "circleId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("circleId")},
						Unique: true,
					},
					{
						Name:   "slug_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("slug")},
						Unique: true,
					},
					{
						Name: "circles_browse_popular",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("joinMode"),
							datastore.AscKey("category"),
							datastore.DescKey("memberCount"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "circles_browse_latest",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("joinMode"),
							datastore.DescKey("createdAt"),
							datastore.DescKey("circleId"),
						},
					},
					{
						Name: "circles_owner_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("ownerAccountId"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
			{
				Name:       circleMembersCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name: "circle_members_circle_account_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("circleId"),
							datastore.AscKey("accountId"),
						},
						Unique: true,
					},
					{
						Name: "circle_members_circle_uid_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("circleId"),
							datastore.AscKey("uid"),
						},
						Unique: true,
					},
					{
						Name: "circle_members_account_joined",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.DescKey("joinedAt"),
						},
					},
					{
						Name: "circle_members_circle_role",
						Keys: []datastore.IndexKey{
							datastore.AscKey("circleId"),
							datastore.AscKey("role"),
							datastore.AscKey("joinedAt"),
						},
					},
				},
			},
			{
				Name:       circleJoinRequestCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "requestId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("requestId")},
						Unique: true,
					},
					{
						Name: "circle_join_requests_circle_status_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("circleId"),
							datastore.AscKey("status"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "circle_join_requests_circle_account_status",
						Keys: []datastore.IndexKey{
							datastore.AscKey("circleId"),
							datastore.AscKey("accountId"),
							datastore.AscKey("status"),
						},
					},
				},
			},
			{
				Name:       circleInvitesCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "inviteId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("inviteId")},
						Unique: true,
					},
					{
						Name: "circle_invites_circle_code_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("circleId"),
							datastore.AscKey("code"),
						},
						Unique: true,
					},
				},
			},
			{
				Name:       circleFlairsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "flairId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("flairId")},
						Unique: true,
					},
					{
						Name: "circle_flairs_circle_order",
						Keys: []datastore.IndexKey{
							datastore.AscKey("circleId"),
							datastore.AscKey("sortOrder"),
							datastore.AscKey("createdAt"),
						},
					},
				},
			},
			{
				Name:       circlePostsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "postId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("postId")},
						Unique: true,
					},
					{
						Name: "circle_posts_pinned_last_replied",
						Keys: []datastore.IndexKey{
							datastore.AscKey("circleId"),
							datastore.DescKey("pinned"),
							datastore.DescKey("lastRepliedAt"),
						},
					},
					{
						Name: "circle_posts_pinned_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("circleId"),
							datastore.DescKey("pinned"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "circle_posts_pinned_hot",
						Keys: []datastore.IndexKey{
							datastore.AscKey("circleId"),
							datastore.DescKey("pinned"),
							datastore.DescKey("hotScore"),
						},
					},
					{
						Name: "circle_posts_essence_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("circleId"),
							datastore.AscKey("essence"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "circle_posts_flair_pinned_last_replied",
						Keys: []datastore.IndexKey{
							datastore.AscKey("circleId"),
							datastore.AscKey("flairId"),
							datastore.DescKey("pinned"),
							datastore.DescKey("lastRepliedAt"),
						},
					},
					{
						Name: "circle_posts_author_status_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("authorAccountId"),
							datastore.AscKey("status"),
							datastore.DescKey("createdAt"),
							datastore.DescKey("postId"),
						},
					},
					{
						Name: "circle_posts_status_tagIds_createdAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.MultikeyKey("tagIds"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
			{
				Name:       removedPostsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "postId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("postId")},
						Unique: true,
					},
					{
						Name: "removed_circle_posts_circle_removed",
						Keys: []datastore.IndexKey{
							datastore.AscKey("circleId"),
							datastore.DescKey("removedAt"),
						},
					},
				},
			},
			{
				Name:       circleBansCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "banId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("banId")},
						Unique: true,
					},
					{
						Name: "circle_bans_circle_account_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("circleId"),
							datastore.AscKey("accountId"),
						},
						Unique: true,
					},
					{
						Name: "circle_bans_circle_uid",
						Keys: []datastore.IndexKey{
							datastore.AscKey("circleId"),
							datastore.AscKey("uid"),
						},
					},
					{
						Name: "circle_bans_circle_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("circleId"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
			{
				Name:       circleModLogsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "logId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("logId")},
						Unique: true,
					},
					{
						Name: "circle_mod_logs_circle_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("circleId"),
							datastore.DescKey("createdAt"),
							datastore.DescKey("logId"),
						},
					},
				},
			},
			{
				Name:       circleCheckinsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name: "circle_checkins_unique_day",
						Keys: []datastore.IndexKey{
							datastore.AscKey("circleId"),
							datastore.AscKey("accountId"),
							datastore.AscKey("dayKey"),
						},
						Unique: true,
					},
					{
						Name: "circle_checkins_account_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
		},
	}
}
