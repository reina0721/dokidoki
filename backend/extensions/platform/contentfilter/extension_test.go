package contentfilter_test

import (
	"testing"

	port "github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/extensions/platform/contentfilter"
)

func TestBindEngineProvidesCheckerAndReloader(t *testing.T) {
	out, err := contentfilter.BindEngine()
	if err != nil {
		t.Fatal(err)
	}
	out.Reloader.Reload([]port.Rule{
		{ID: "1", Word: "forbidden", Action: port.ActionReject, Category: "policy"},
	})
	d := out.Checker.Check(t.Context(), "contains f.o.r.b.i.d.d.e.n term")
	if d.Action != port.ActionReject {
		t.Fatalf("expected reject, got %+v", d)
	}
}
