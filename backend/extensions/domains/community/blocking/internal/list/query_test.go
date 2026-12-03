package list

import (
	"testing"
)

func TestAbsentCredentialsOmitListAndReturnNegativeCount(t *testing.T) {
	for _, credentials := range [][2]string{{"", ""}, {"uuid", ""}, {"", "token"}} {
		r := (Query{}).List(t.Context(), credentials[0], credentials[1], BlockListQuery{Type: "tag"})
		if r.State != MissingSession || r.Rows != nil {
			t.Fatalf("anonymous reply %+v", r)
		}
	}
}
