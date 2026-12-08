package store

import "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"

func collections() []datastore.CollectionSpec {
	return []datastore.CollectionSpec{
		{
			Name: "general-email-verification-codes",
			Indexes: []datastore.IndexSpec{
				{Name: "email_1", Keys: []datastore.IndexKey{datastore.AscKey("email")}, Unique: true},
				{Name: "emailLowerCase_1", Keys: []datastore.IndexKey{datastore.AscKey("emailLowerCase")}, Unique: true},
			},
		},
		{
			Name: "general-2fa-email-verification-codes",
			Indexes: []datastore.IndexSpec{
				{Name: "uuid_1", Keys: []datastore.IndexKey{datastore.AscKey("uuid")}, Unique: true},
			},
		},
		{
			Name: "user-totp-authenticators",
			Indexes: []datastore.IndexSpec{
				{Name: "otpAuth_1", Keys: []datastore.IndexKey{datastore.AscKey("otpAuth")}, Unique: true},
				{
					Name:   "UUID_1_secret_1",
					Keys:   []datastore.IndexKey{datastore.AscKey("UUID"), datastore.AscKey("secret")},
					Unique: true,
				},
			},
		},
		{
			Name:        "magic-login-tokens",
			RetentionAt: "expiresAt",
			Indexes: []datastore.IndexSpec{
				{Name: "tokenHash_1", Keys: []datastore.IndexKey{datastore.AscKey("tokenHash")}, Unique: true},
				{
					Name: "magic_link_email_created",
					Keys: []datastore.IndexKey{datastore.AscKey("emailLowerCase"), datastore.DescKey("createdAt")},
				},
			},
		},
		{
			Name: "verification-delivery-statements",
			Indexes: []datastore.IndexSpec{
				{
					Name: "open_1_reservedAt_1__id_1",
					Keys: []datastore.IndexKey{datastore.AscKey("open"), datastore.AscKey("reservedAt"), datastore.AscKey("_id")},
				},
			},
		},
	}
}
