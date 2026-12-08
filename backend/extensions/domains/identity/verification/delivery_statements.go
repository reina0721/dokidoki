package verification

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store/statement"
)

func BindReceiptReview(st datastore.Store) (result api.ReceiptReview, err error) {
	return statement.New(st), nil
}
