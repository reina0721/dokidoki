package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	colVault     = "vanity-vault"
	colSkipRules = "vanity-skip-rules"
	colVouchers  = "vanity-vouchers"
	colHandles   = "vanity-handles"
)

func collections() []datastore.CollectionSpec {
	return []datastore.CollectionSpec{
		{
			Name:       colVault,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "entryId_unique", Keys: []datastore.IndexKey{datastore.AscKey("entryId")}, Unique: true},
				{Name: "kind_number_unique", Keys: []datastore.IndexKey{datastore.AscKey("kind"), datastore.AscKey("number")}, Unique: true},
				{Name: "kind_status_tier_number", Keys: []datastore.IndexKey{datastore.AscKey("kind"), datastore.AscKey("status"), datastore.AscKey("tier"), datastore.AscKey("number")}},
				{Name: "assigned_account", Keys: []datastore.IndexKey{datastore.AscKey("assignedAccountId")}},
			},
		},
		{
			Name:       colSkipRules,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "ruleId_unique", Keys: []datastore.IndexKey{datastore.AscKey("ruleId")}, Unique: true},
				{Name: "kind_enabled", Keys: []datastore.IndexKey{datastore.AscKey("kind"), datastore.AscKey("enabled")}},
			},
		},
		{
			Name:       colVouchers,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "voucherId_unique", Keys: []datastore.IndexKey{datastore.AscKey("voucherId")}, Unique: true},
				{Name: "voucherCode_unique", Keys: []datastore.IndexKey{datastore.AscKey("voucherCode")}, Unique: true},
				{Name: "owner_status_created", Keys: []datastore.IndexKey{datastore.AscKey("ownerAccountId"), datastore.AscKey("status"), datastore.DescKey("createdAt")}},
				{Name: "redeemed_by_account", Keys: []datastore.IndexKey{datastore.AscKey("redeemedByAccountId")}},
			},
		},
		{
			Name:       colHandles,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "normalizedHandle_unique", Keys: []datastore.IndexKey{datastore.AscKey("normalizedHandle")}, Unique: true},
				{Name: "accountId_unique", Keys: []datastore.IndexKey{datastore.AscKey("accountId")}, Unique: true},
				{Name: "uid_lookup", Keys: []datastore.IndexKey{datastore.AscKey("uid")}},
			},
		},
	}
}
