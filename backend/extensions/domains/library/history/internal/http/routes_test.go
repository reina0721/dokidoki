package httpapi

import (
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"testing"
)

type routes struct {
	got    []transport.Route
	reject int
}

func (r *routes) AddRoute(route transport.Route) error {
	r.got = append(r.got, route)
	if len(r.got) == r.reject {
		return errors.New("duplicate route")
	}
	return nil
}
func TestRoutesAndPartialRejection(t *testing.T) {
	for _, failAt := range []int{0, 1, 2} {
		r := &routes{reject: failAt}
		err := (Handlers{}).Register(r)
		if (err != nil) != (failAt != 0) {
			t.Fatal(err)
		}
		names := []string{"POST /history/merge", "GET /history/filter"}
		count := 2
		if failAt == 1 {
			count = 1
		}
		if len(r.got) != count {
			t.Fatal(len(r.got))
		}
		for i, v := range r.got {
			if v.Handle == nil || v.OperationOwner != "history" || v.OperationName != names[i] || v.ID != names[i] || v.Method+" "+v.Path != names[i] {
				t.Fatal(v)
			}
		}
	}
}
