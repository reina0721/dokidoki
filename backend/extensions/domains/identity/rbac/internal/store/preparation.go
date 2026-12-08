package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "rbac",
		Order:    10,
		Suborder: 0,
		Collections: []datastore.CollectionSpec{
			{
				Name:       rbacPaths,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "apiPath_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("apiPath")},
						Unique: true,
					},
					{
						Name:   "apiPathUuid_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("apiPathUuid")},
						Unique: true,
					},
				},
			},
			{
				Name:       rbacRoles,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "roleName_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("roleName")},
						Unique: true,
					},
					{
						Name:   "roleUuid_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("roleUuid")},
						Unique: true,
					},
				},
			},
		},
	}
}
