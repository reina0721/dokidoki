package maintenance

import (
	"context"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
)

const accountsRetentionGroup = "retention-accounts-auth"

func Retention(store datastore.Store) port.Retention {
	return port.Retention{
		ID:      "accounts",
		Version: 1,
		Count: func(ctx context.Context, _ time.Time) ([]port.Tally, error) {
			if store == nil {
				return nil, errors.New("accounts retention store unavailable")
			}
			var records, tokenPresent, passwordDigestPresent, bootstrapHintPresent, passwordHintPresent, factorConfigured int64
			err := store.ScanCollection(ctx, "user-auths", 512, func(rows []datastore.RawDoc) error {
				for _, row := range rows {
					records++
					if nonEmptyString(row.Doc["token"]) {
						tokenPresent++
					}
					if nonEmptyString(row.Doc["passwordHashHash"]) {
						passwordDigestPresent++
					}
					if nonEmptyString(row.Doc["userDataBootstrapHint"]) {
						bootstrapHintPresent++
					}
					if nonEmptyString(row.Doc["passwordHint"]) {
						passwordHintPresent++
					}
					if nonEmptyString(row.Doc["authenticatorType"]) {
						factorConfigured++
					}
				}
				return nil
			})
			if err != nil && !errors.Is(err, datastore.ErrNotFound) {
				return nil, err
			}
			return []port.Tally{
				{Group: accountsRetentionGroup, Class: "bootstrapHintPresent", Count: bootstrapHintPresent},
				{Group: accountsRetentionGroup, Class: "factorConfigured", Count: factorConfigured},
				{Group: accountsRetentionGroup, Class: "passwordDigestPresent", Count: passwordDigestPresent},
				{Group: accountsRetentionGroup, Class: "passwordHintPresent", Count: passwordHintPresent},
				{Group: accountsRetentionGroup, Class: "records", Count: records},
				{Group: accountsRetentionGroup, Class: "tokenPresent", Count: tokenPresent},
			}, nil
		},
	}
}

func nonEmptyString(v any) bool {
	s, ok := v.(string)
	return ok && s != ""
}
