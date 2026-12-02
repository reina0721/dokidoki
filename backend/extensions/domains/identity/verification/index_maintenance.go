package verification

import "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"

// RegisterIndexInspections describes this owner's read-only checks for maintenance releases.
func RegisterIndexInspections(out maintenance.IndexSink) error {
	return maintenance.AddIndexes(out,
		maintenance.Index{ID: "verification.email", Collection: "general-email-verification-codes", Keys: maintenance.Equal("email"), Unique: true},
		maintenance.Index{ID: "verification.email-lower", Collection: "general-email-verification-codes", Keys: maintenance.Equal("emailLowerCase"), Unique: true},
		maintenance.Index{ID: "verification.email-created", Collection: "general-email-verification-codes", Keys: maintenance.Equal("verificationCreatedDate"), Unique: true},
		maintenance.Index{ID: "verification.factor-uuid", Collection: "general-2fa-email-verification-codes", Keys: maintenance.Equal("uuid"), Unique: true},
		maintenance.Index{ID: "verification.factor-created", Collection: "general-2fa-email-verification-codes", Keys: maintenance.Equal("verificationCreatedDate"), Unique: true},
		maintenance.Index{ID: "verification.authenticator-uri", Collection: "user-totp-authenticators", Keys: maintenance.Equal("otpAuth"), Unique: true},
		maintenance.Index{ID: "verification.authenticator-owner", Collection: "user-totp-authenticators", Keys: maintenance.Equal("UUID", "secret"), Unique: true},
	)
}
