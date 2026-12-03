//go:build !dokidoki_independent_store

package verification

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/mongo/statement"
)

type DeliveryStatements = statement.Ledger

func RegisterDeliveryStatements(db Database) (result *DeliveryStatements, err error) {
	return statement.New(db), nil
}

func BindReceiptReview(db Database) (result api.ReceiptReview, err error) {
	return statement.New(db), nil
}
