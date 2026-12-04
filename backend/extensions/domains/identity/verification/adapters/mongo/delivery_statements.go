package mongo

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store/mongo/statement"
)

func BindReceiptReview(db Database) (result api.ReceiptReview, err error) {
	return statement.New(db), nil
}
