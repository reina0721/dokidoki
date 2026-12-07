// Package maintenance contains this owner's native read-only maintenance plans.
package maintenance

import (
	"context"

	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type inspector interface {
	InspectMongo(context.Context, []docconn.IndexPlan) ([]port.Finding, error)
}

func Inspection(conn docconn.Connection) port.Inspection {
	return inspection(docconn.NewReader(conn))
}

func inspection(reader inspector) port.Inspection {
	return port.Inspection{ID: "verification", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		return reader.InspectMongo(ctx, []docconn.IndexPlan{
			{ID: "verification.email", Collection: "general-email-verification-codes", Keys: bson.D{{Key: "email", Value: 0}}, Unique: true},
			{ID: "verification.email-lower", Collection: "general-email-verification-codes", Keys: bson.D{{Key: "emailLowerCase", Value: 0}}, Unique: true},
			{ID: "verification.factor-uuid", Collection: "general-2fa-email-verification-codes", Keys: bson.D{{Key: "uuid", Value: 0}}, Unique: true},
			{ID: "verification.authenticator-uri", Collection: "user-totp-authenticators", Keys: bson.D{{Key: "otpAuth", Value: 0}}, Unique: true},
			{ID: "verification.authenticator-owner", Collection: "user-totp-authenticators", Keys: bson.D{{Key: "UUID", Value: 0}, {Key: "secret", Value: 0}}, Unique: true},
			{ID: "verification.magic-link.token-hash", Collection: "magic-login-tokens", Keys: bson.D{{Key: "tokenHash", Value: 0}}, Unique: true},
			{ID: "verification.magic-link.expires-ttl", Collection: "magic-login-tokens", Keys: bson.D{{Key: "expiresAt", Value: 1}}},
			{ID: "verification.magic-link.email-created", Collection: "magic-login-tokens", Keys: bson.D{{Key: "emailLowerCase", Value: 1}, {Key: "createdAt", Value: -1}}},
		})
	}}
}
