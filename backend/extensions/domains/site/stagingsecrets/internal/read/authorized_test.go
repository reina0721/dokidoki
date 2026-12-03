package read

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
)

type recordRead func(context.Context, audit.Event) error

func (r recordRead) Record(ctx context.Context, e audit.Event) error { return r(ctx, e) }

type partialRead struct{}

func (partialRead) Staging(context.Context) (map[string]json.RawMessage, error) {
	return map[string]json.RawMessage{"partial": json.RawMessage("true")}, FetchFailed
}

func TestAuthorizedFailureDropsPartialObject(t *testing.T) {
	got := Authorized(t.Context(), partialRead{}, nil, nil, "actor")
	if !got.Admitted || got.Values != nil || got.Err != FetchFailed {
		t.Fatal("failed read exposed the partial object")
	}
}

func TestAuthorizedReadPreservesContextAuditOrderAndSafeFailures(t *testing.T) {
	ctx := t.Context()
	for _, tc := range []struct {
		input   string
		want    Problem
		outcome audit.Outcome
	}{
		{`{}`, "", audit.Succeeded},
		{`null`, InvalidJSON, audit.Failed},
	} {
		var order []string
		svc := New("dev", reader(func(inner context.Context, name string) (string, bool, error) {
			if ctx != inner || name != "console.staging-backend" {
				t.Fatal("request context or selected name changed")
			}
			order = append(order, "read")
			return tc.input, true, nil
		}))
		rec := recordRead(func(inner context.Context, e audit.Event) error {
			if inner != ctx || e.Actor != audit.UUID("actor") || e.Action != audit.Define("stagingsecrets.read") {
				t.Fatal(e)
			}
			order = append(order, string(e.Outcome))
			return audit.ErrUnconfirmed
		})
		result := Authorized(ctx, svc, rec, nil, "actor")
		if !result.Admitted || !reflect.DeepEqual(order, []string{"allowed", "read", string(tc.outcome)}) {
			t.Fatal(result, order)
		}
		if tc.want == "" {
			if result.Err != nil || result.Values == nil {
				t.Fatal(result)
			}
		} else if result.Err != tc.want || result.Values != nil {
			t.Fatal(result)
		}
	}
}
