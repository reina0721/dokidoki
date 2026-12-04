package mongoassets

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/tests/editions/testdata/assetcompletion"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"testing"
	"time"
)

func TestVerifiedUploadBindsReservationAndObjectVersion(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, time.Minute)
	pool := mongoadapters.ForDatabase(db)
	store := Store{Pool: pool, Transactions: new(transaction.Owner)}
	completion.Check(t, pool, store, store, store, func(slot string) string {
		var row struct{ Source string }
		err := db.Collection(references).FindOne(ctx, bson.M{"_id.entity": "video/18", "_id.slot": slot}).Decode(&row)
		if err != nil {
			t.Fatal(err)
		}
		return row.Source
	})
}
