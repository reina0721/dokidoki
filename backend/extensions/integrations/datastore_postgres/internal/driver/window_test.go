package driver

import (
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

func queueFilter() datastore.Filter {
	now := time.Date(2026, 12, 8, 12, 0, 0, 1, time.UTC)
	return datastore.And(datastore.Eq("queue", "q"), datastore.In("kind", []string{"x", "y"}), datastore.FieldCmp("attempts", datastore.OpLt, "maxAttempts"),
		datastore.Or(datastore.And(datastore.Eq("status", "pending"), datastore.Lte("runAt", now)), datastore.And(datastore.Eq("status", "running"), datastore.Exists("leaseUntil", true), datastore.Ne("leaseUntil", nil), datastore.Lte("leaseUntil", now))))
}

func queueOrder() []datastore.SortField {
	return []datastore.SortField{datastore.Desc("priority"), datastore.Asc("runAt"), datastore.Asc("createdAt")}
}

func TestExactPostgresQueueAndBindings(t *testing.T) {
	c, err := CompileFilter(queueFilter())
	if err != nil {
		t.Fatal(err)
	}
	if !c.Exact || !strings.Contains(c.SQL, "maxAttempts") {
		t.Errorf("queue expression not exact: %s", c.SQL)
	}
	for _, f := range []datastore.Filter{
		datastore.Or(datastore.Eq("x", "value"), datastore.Regex("x", "foo", false)),
		datastore.And(datastore.Eq("x", "value"), datastore.In("y", []int{})),
	} {
		got, err := CompileFilter(f)
		if err != nil || len(got.Args) != 0 {
			t.Errorf("folded clause leaked args: %+v err=%v", got, err)
		}
	}
}
