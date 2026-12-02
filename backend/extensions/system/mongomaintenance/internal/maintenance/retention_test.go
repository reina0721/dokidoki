package maintenance

import (
	"bytes"
	"strings"
	"testing"

	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestRetentionRejectsRawCollectionWithViewName(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	const private = "synthetic-unfiltered-sentinel"
	if _, err := db.Collection("shadow").InsertOne(ctx, bson.M{"private": private}); err != nil {
		t.Fatal(err)
	}
	reports := new(Reports)
	r := port.Retention{ID: "fixture", Views: []port.RetentionView{{Name: "shadow", Counts: port.Flags("private")}}}
	if err := reports.AddReport(r); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	adapter := mongoadapters.ForDatabase(db)
	u, err := Job(Settings{Mode: "retention", Report: "fixture"}, adapter, adapter, new(Inspections), new(Repairs), reports, &buf)
	if err != nil {
		t.Fatal(err)
	}
	err = u.Start(ctx, nil, nil)
	if err == nil || strings.Contains(err.Error(), private) || bytes.Contains(buf.Bytes(), []byte(private)) || !strings.Contains(buf.String(), `"failure":"database_or_definition"`) || strings.Contains(buf.String(), `"retention":[`) {
		t.Fatal("raw collection masqueraded as authorized view")
	}
	if n, err := db.Collection("shadow").CountDocuments(ctx, bson.M{"private": private}); err != nil || n != 1 {
		t.Fatal("read-only failure changed source", err)
	}
}
