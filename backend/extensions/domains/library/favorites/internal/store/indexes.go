package store

import "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"

func favoritesCollections() []datastore.CollectionSpec {
	return []datastore.CollectionSpec{
		{
			Name:       collectionFavorites,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{
					Name:   "favorites_id_unique",
					Keys:   []datastore.IndexKey{datastore.AscKey("favoritesId")},
					Unique: true,
				},
				{
					Name: "favorites_creator",
					Keys: []datastore.IndexKey{datastore.AscKey("creator")},
				},
				{
					Name: "favorites_owner_created",
					Keys: []datastore.IndexKey{
						datastore.AscKey("ownerAccountId"),
						datastore.AscKey("createdAt"),
					},
				},
				{
					Name: "favorites_owner_updated_id",
					Keys: []datastore.IndexKey{
						datastore.AscKey("ownerAccountId"),
						datastore.AscKey("updatedAt"),
						datastore.AscKey("favoritesId"),
					},
				},
			},
		},
		{
			Name:       collectionFavoriteItems,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{
					Name: "favorite_items_unique",
					Keys: []datastore.IndexKey{
						datastore.AscKey("favoriteId"),
						datastore.AscKey("videoUuid"),
					},
					Unique: true,
				},
				{
					Name: "favorite_items_added_list",
					Keys: []datastore.IndexKey{
						datastore.AscKey("favoriteId"),
						datastore.AscKey("addedAt"),
						datastore.AscKey("videoUuid"),
					},
				},
				{
					Name: "favorite_items_weight_list",
					Keys: []datastore.IndexKey{
						datastore.AscKey("favoriteId"),
						datastore.AscKey("sortWeight"),
						datastore.AscKey("addedAt"),
					},
				},
				{
					Name: "favorite_items_polymorphic_unique",
					Keys: []datastore.IndexKey{
						datastore.AscKey("favoriteId"),
						datastore.AscKey("targetType"),
						datastore.AscKey("targetRef"),
					},
					Unique: true,
					PartialFilter: datastore.And(
						datastore.Exists("targetType", true),
						datastore.Gt("targetType", ""),
					),
				},
			},
		},
		{
			Name:       collectionFavoriteSubs,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{
					Name: "favorite_subs_unique",
					Keys: []datastore.IndexKey{
						datastore.AscKey("favoriteId"),
						datastore.AscKey("subscriberAccountId"),
					},
					Unique: true,
				},
				{
					Name: "favorite_subs_list",
					Keys: []datastore.IndexKey{
						datastore.AscKey("subscriberAccountId"),
						datastore.DescKey("createdAt"),
					},
				},
			},
		},
		{
			Name:       collectionFavoriteCollabs,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{
					Name: "favorite_collabs_unique",
					Keys: []datastore.IndexKey{
						datastore.AscKey("favoriteId"),
						datastore.AscKey("collaboratorAccountId"),
					},
					Unique: true,
				},
				{
					Name: "favorite_collabs_member",
					Keys: []datastore.IndexKey{
						datastore.AscKey("collaboratorAccountId"),
						datastore.DescKey("createdAt"),
					},
				},
			},
		},
		{
			Name:       collectionFavoriteCollabLogs,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{
					Name: "favorite_collab_logs_recent",
					Keys: []datastore.IndexKey{
						datastore.AscKey("favoriteId"),
						datastore.DescKey("createdAt"),
					},
				},
			},
		},
	}
}
