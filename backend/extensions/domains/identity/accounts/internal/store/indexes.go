package store

import "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"

func collections() []datastore.CollectionSpec {
	return []datastore.CollectionSpec{
		{
			Name: "user-auths",
			Indexes: []datastore.IndexSpec{
				{Name: "UUID_1", Keys: []datastore.IndexKey{datastore.AscKey("UUID")}, Unique: true},
				{Name: "uid_1", Keys: []datastore.IndexKey{datastore.AscKey("uid")}, Unique: true},
				{Name: "email_1", Keys: []datastore.IndexKey{datastore.AscKey("email")}, Unique: true},
				{Name: "emailLowerCase_1", Keys: []datastore.IndexKey{datastore.AscKey("emailLowerCase")}, Unique: true},
				{
					Name: "account_restriction_state",
					Keys: []datastore.IndexKey{
						datastore.AscKey("restrictionState"),
						datastore.DescKey("restrictedAt"),
						datastore.AscKey("uid"),
					},
				},
				{
					Name: "account_lifecycle_scheduled_deletion",
					Keys: []datastore.IndexKey{
						datastore.AscKey("lifecycleState"),
						datastore.AscKey("scheduledDeletionAt"),
					},
				},
			},
		},
		{
			Name:        "user_sessions",
			RetentionAt: "expiresAtDate",
			Indexes: []datastore.IndexSpec{
				{Name: "sessionId_1", Keys: []datastore.IndexKey{datastore.AscKey("sessionId")}, Unique: true},
				{Name: "tokenHash_1", Keys: []datastore.IndexKey{datastore.AscKey("tokenHash")}, Unique: true},
				{
					Name: "account_active_sessions",
					Keys: []datastore.IndexKey{
						datastore.AscKey("accountId"),
						datastore.AscKey("revokedAt"),
					},
				},
			},
		},
		{
			Name:        "user_refresh_tokens",
			RetentionAt: "expiresAtDate",
			Indexes: []datastore.IndexSpec{
				{Name: "tokenHash_1", Keys: []datastore.IndexKey{datastore.AscKey("tokenHash")}, Unique: true},
				{Name: "familyId_1", Keys: []datastore.IndexKey{datastore.AscKey("familyId")}},
				{Name: "sessionId_1", Keys: []datastore.IndexKey{datastore.AscKey("sessionId")}},
				{
					Name: "account_active_refresh_tokens",
					Keys: []datastore.IndexKey{
						datastore.AscKey("accountId"),
						datastore.AscKey("revokedAt"),
					},
				},
			},
		},
		{
			Name: "registration-policies",
		},
		{
			Name: "entrance-quiz-bank",
			Indexes: []datastore.IndexSpec{
				{Name: "questionId_1", Keys: []datastore.IndexKey{datastore.AscKey("questionId")}, Unique: true},
				{
					Name: "entrance_quiz_active_order",
					Keys: []datastore.IndexKey{
						datastore.AscKey("active"),
						datastore.AscKey("order"),
					},
				},
			},
		},
		{
			Name:        "entrance-quiz-passes",
			RetentionAt: "expiresAtDate",
			Indexes: []datastore.IndexSpec{
				{Name: "tokenHash_1", Keys: []datastore.IndexKey{datastore.AscKey("tokenHash")}, Unique: true},
			},
		},
	}
}
