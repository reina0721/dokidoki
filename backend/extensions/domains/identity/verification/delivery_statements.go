package verification

import "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/statement"

type DeliveryStatements = statement.Ledger

func RegisterDeliveryStatements(db Database) (*DeliveryStatements, error) {
	return statement.New(db), nil
}
