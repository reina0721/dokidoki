package store

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Indexes interface {
	EnsureUniqueFields(context.Context, *mongo.Collection, ...string) error
	EnsureIndexes(context.Context, *mongo.Collection, bool, ...[]string) error
}

func EnsureUserFactorIndexes(ctx context.Context, db *mongo.Database, indexes Indexes) error {
	if err := indexes.EnsureUniqueFields(ctx, db.Collection("general-email-verification-codes"), "email", "emailLowerCase", "verificationCreatedDate"); err != nil {
		return err
	}
	if err := indexes.EnsureUniqueFields(ctx, db.Collection("general-2fa-email-verification-codes"), "uuid", "verificationCreatedDate"); err != nil {
		return err
	}
	return indexes.EnsureIndexes(ctx, db.Collection("user-totp-authenticators"), true, []string{"otpAuth"}, []string{"UUID", "secret"})
}
