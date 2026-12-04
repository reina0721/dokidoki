package maintenance

import (
	"bytes"
	"context"
	"errors"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"testing"
	"time"
)

func TestRetentionPublishesNoPartialResults(t *testing.T) {
	ctx := t.Context()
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
	unit, err := Job(Settings{Mode: "retention"}, nil, new(Inspections), new(Repairs), reports, nil, &buf)
	if err != nil {
		t.Fatal(err)
	}
	err = unit.Start(ctx, nil, nil)
	if err == nil || bytes.Contains(buf.Bytes(), []byte("private-input")) || bytes.Contains(buf.Bytes(), []byte("first")) || !bytes.Contains(buf.Bytes(), []byte(`"failure":"database_or_definition"`)) {
		t.Fatal("partial or unsafe retention report")
	}
}

type frozenClock struct {
	calls int
	at    time.Time
}

func (c *frozenClock) Now() time.Time { c.calls++; return c.at }
func TestRetentionUsesOneClockReadingForAllOwners(t *testing.T) {
	fixed := &frozenClock{at: time.Date(2024, 1, 1, 10, 0, 0, 0, time.UTC)}
	reports := new(Reports)
	for _, id := range []string{"two", "one"} {
		err := reports.AddReport(port.Retention{ID: id, Version: 1, Count: func(_ context.Context, at time.Time) ([]port.Tally, error) {
			if !at.Equal(fixed.at) {
				t.Fatalf("owner %s got %v", id, at)
			}
			return []port.Tally{{Group: "today", Class: "records", Count: 1}}, nil
		}})
		if err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	unit, err := Job(Settings{Mode: "retention"}, nil, new(Inspections), new(Repairs), reports, fixed, &out)
	if err != nil {
		t.Fatal(err)
	}
	if err := unit.Start(t.Context(), nil, nil); err != nil {
		t.Fatal(err)
	}
	const want = "{\"mode\":\"retention\",\"asOf\":\"2024-01-01T10:00:00Z\",\"retention\":[{\"owner\":\"one\",\"view\":\"today\",\"class\":\"records\",\"count\":1},{\"owner\":\"two\",\"view\":\"today\",\"class\":\"records\",\"count\":1}]}\n"
	if out.String() != want || fixed.calls != 1 {
		t.Fatalf("clock calls %d, output %q", fixed.calls, out.String())
	}
}
