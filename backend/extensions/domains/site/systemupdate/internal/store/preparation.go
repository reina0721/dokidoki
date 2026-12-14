package store

import "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"

const (
	ConfigCollection     = "system-update-config"
	TargetsCollection    = "system-update-targets"
	OperationsCollection = "system-update-operations"
)

// Schema returns the engine-agnostic datastore.schemas@1 specification for domains.systemupdate.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "system-update",
		Order:    160,
		Suborder: 0,
		Collections: []datastore.CollectionSpec{
			{
				Name:       ConfigCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "system_update_config_key_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("configKey")},
						Unique: true,
					},
				},
			},
			{
				Name:       TargetsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "system_update_target_id_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("targetId")},
						Unique: true,
					},
				},
			},
			{
				Name:       OperationsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "system_update_operation_id_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("operationId")},
						Unique: true,
					},
					{
						Name: "system_update_operations_timeline",
						Keys: []datastore.IndexKey{
							datastore.DescKey("createdAt"),
							datastore.DescKey("operationId"),
						},
					},
				},
			},
		},
	}
}
