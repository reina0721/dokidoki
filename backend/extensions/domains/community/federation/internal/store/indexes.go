package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	colActors         = "federation-actors"
	colFollowers      = "federation-followers"
	colInbox          = "federation-inbox"
	colActivities     = "federation-activities"
	colDomainPolicies = "federation-domain-policies"
)

func collections() []datastore.CollectionSpec {
	return []datastore.CollectionSpec{
		{
			Name: colActors,
			Indexes: []datastore.IndexSpec{
				{Name: "accountId_unique", Keys: []datastore.IndexKey{datastore.AscKey("accountId")}, Unique: true},
				{Name: "handleLower_unique", Keys: []datastore.IndexKey{datastore.AscKey("handleLower")}, Unique: true},
				{
					Name:          "did_unique",
					Keys:          []datastore.IndexKey{datastore.AscKey("did")},
					Unique:        true,
					PartialFilter: datastore.Gt("did", ""),
				},
			},
		},
		{
			Name: colFollowers,
			Indexes: []datastore.IndexSpec{
				{Name: "handle_remoteActor_unique", Keys: []datastore.IndexKey{datastore.AscKey("localHandleLower"), datastore.AscKey("remoteActorId")}, Unique: true},
				{Name: "handle_status_created", Keys: []datastore.IndexKey{datastore.AscKey("localHandleLower"), datastore.AscKey("status"), datastore.DescKey("createdAt")}},
			},
		},
		{
			Name: colInbox,
			Indexes: []datastore.IndexSpec{
				{Name: "recipient_actor_activity_unique", Keys: []datastore.IndexKey{datastore.AscKey("localHandleLower"), datastore.AscKey("actorUri"), datastore.AscKey("activityId")}, Unique: true},
				{Name: "inbox_account", Keys: []datastore.IndexKey{datastore.AscKey("accountId")}},
			},
		},
		{
			Name: colActivities,
			Indexes: []datastore.IndexSpec{
				{Name: "activityId_unique", Keys: []datastore.IndexKey{datastore.AscKey("activityId")}, Unique: true},
				{Name: "handle_direction_created", Keys: []datastore.IndexKey{datastore.AscKey("localHandleLower"), datastore.AscKey("direction"), datastore.DescKey("createdAt")}},
				{Name: "account_created", Keys: []datastore.IndexKey{datastore.AscKey("accountId"), datastore.DescKey("createdAt")}},
			},
		},
		{
			Name: colDomainPolicies,
			Indexes: []datastore.IndexSpec{
				{Name: "domain_unique", Keys: []datastore.IndexKey{datastore.AscKey("domain")}, Unique: true},
			},
		},
	}
}
