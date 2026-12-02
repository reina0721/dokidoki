package list

import (
	"testing"

	wire "github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/http"
)

func TestAbsentCredentialsOmitListAndReturnNegativeCount(t *testing.T) {
	for _, credentials := range [][2]string{{"", ""}, {"uuid", ""}, {"", "token"}} {
		r := (Query{}).List(t.Context(), credentials[0], credentials[1], wire.BlockListQuery{Type: "tag"})
		if r.Success || r.BlocklistCount == nil || *r.BlocklistCount != -1 || r.Result != nil || r.Message != "获取黑名单失败，用户未登录" {
			t.Fatalf("anonymous reply %+v", r)
		}
	}
}
