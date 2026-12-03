package verification

import "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/statement"

type DeliveryStatements = statement.Ledger

func RegisterDeliveryStatements(db Database) (result *DeliveryStatements, err error) {
	return statement.New(db), nil
}
