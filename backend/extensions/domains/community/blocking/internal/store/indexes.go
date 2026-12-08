package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

func blockIndexes() []datastore.IndexSpec {
	return []datastore.IndexSpec{
		{
			Name:   "ruleId_1",
			Keys:   []datastore.IndexKey{datastore.AscKey("ruleId")},
			Unique: true,
		},
		{
			Name: "operatorUUID_1_type_1_value_1",
			Keys: []datastore.IndexKey{
				datastore.AscKey("operatorUUID"),
				datastore.AscKey("type"),
				datastore.AscKey("value"),
			},
			Unique: true,
		},
		{
			Name: "createDateTime_1",
			Keys: []datastore.IndexKey{datastore.AscKey("createDateTime")},
		},
		{
			Name: "operatorUid_1_value_1_type_1",
			Keys: []datastore.IndexKey{
				datastore.AscKey("operatorUid"),
				datastore.AscKey("value"),
				datastore.AscKey("type"),
			},
		},
		{
			Name: "operatorUUID_1_type_1_createDateTime_1",
			Keys: []datastore.IndexKey{
				datastore.AscKey("operatorUUID"),
				datastore.AscKey("type"),
				datastore.AscKey("createDateTime"),
			},
		},
	}
}
