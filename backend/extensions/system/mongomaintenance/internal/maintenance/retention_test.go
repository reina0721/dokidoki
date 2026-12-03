package maintenance

import (
	"bytes"
	"context"
	"errors"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"testing"
	"time"
)

func TestRetentionPublishesNoPartialResults(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	reports := new(Reports)
	for _, id := range []string{"one", "two"} {
		if err := reports.AddReport(port.Retention{ID: id, Version: 1, Count: func(context.Context, time.Time) ([]port.Tally, error) {
			if id == "two" {
				return nil, errors.New("private-input")
			}
			return []port.Tally{{Group: "first", Class: "records", Count: 3}}, nil
		}}); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	adapter := mongoadapters.ForDatabase(db)
	unit, err := Job(Settings{Mode: "retention"}, adapter, adapter, new(Inspections), new(Repairs), reports, &buf)
	if err != nil {
		t.Fatal(err)
	}
	err = unit.Start(ctx, nil, nil)
	if err == nil || bytes.Contains(buf.Bytes(), []byte("private-input")) || bytes.Contains(buf.Bytes(), []byte("first")) || !bytes.Contains(buf.Bytes(), []byte(`"failure":"database_or_definition"`)) {
		t.Fatal("partial or unsafe retention report")
	}
}
