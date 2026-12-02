package accounts

import "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"

// RegisterIndexInspections describes this owner's read-only checks for maintenance releases.
func RegisterIndexInspections(out maintenance.IndexSink) error {
	return maintenance.AddIndexes(out,
		maintenance.Index{ID: "accounts.uuid", Collection: "user-auths", Keys: maintenance.Equal("UUID"), Unique: true},
		maintenance.Index{ID: "accounts.uid", Collection: "user-auths", Keys: maintenance.Equal("uid"), Unique: true},
		maintenance.Index{ID: "accounts.email", Collection: "user-auths", Keys: maintenance.Equal("email"), Unique: true},
		maintenance.Index{ID: "accounts.email-lower", Collection: "user-auths", Keys: maintenance.Equal("emailLowerCase"), Unique: true},
		maintenance.Index{ID: "accounts.token", Collection: "user-auths", Keys: maintenance.Equal("token"), Unique: true},
	)
}
