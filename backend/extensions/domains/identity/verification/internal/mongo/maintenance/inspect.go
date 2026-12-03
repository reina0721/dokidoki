// Package maintenance contains this owner's native read-only maintenance plans.
package maintenance

import (
	"context"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type plan = struct {
	ID, Collection string
	Keys           bson.D
	Fields         []string
	Unique, Legacy bool
}
type Inspector interface {
	InspectMongo(context.Context, []plan) ([]port.Finding, error)
}

func Inspection(reader Inspector) port.Inspection {
	return port.Inspection{ID: "verification", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		return reader.InspectMongo(ctx, []plan{
			{ID: "verification.email", Collection: "general-email-verification-codes", Keys: bson.D{{Key: "email", Value: 0}}, Unique: true},
			{ID: "verification.email-lower", Collection: "general-email-verification-codes", Keys: bson.D{{Key: "emailLowerCase", Value: 0}}, Unique: true},
			{ID: "verification.email-created", Collection: "general-email-verification-codes", Keys: bson.D{{Key: "verificationCreatedDate", Value: 0}}, Unique: true},
			{ID: "verification.factor-uuid", Collection: "general-2fa-email-verification-codes", Keys: bson.D{{Key: "uuid", Value: 0}}, Unique: true},
			{ID: "verification.factor-created", Collection: "general-2fa-email-verification-codes", Keys: bson.D{{Key: "verificationCreatedDate", Value: 0}}, Unique: true},
			{ID: "verification.authenticator-uri", Collection: "user-totp-authenticators", Keys: bson.D{{Key: "otpAuth", Value: 0}}, Unique: true},
			{ID: "verification.authenticator-owner", Collection: "user-totp-authenticators", Keys: bson.D{{Key: "UUID", Value: 0}, {Key: "secret", Value: 0}}, Unique: true},
		})
	}}
}
