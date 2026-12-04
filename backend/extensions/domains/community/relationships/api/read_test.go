package api_test

import (
	"context"
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/relations"
)

func TestFollowingRequiresOneDirectedEdge(t *testing.T) {
	ctx := t.Context()
	failure := errors.New("edge lookup failed")
	for _, test := range []struct {
		n    int64
		err  error
		want bool
	}{
		{0, nil, false}, {1, nil, true}, {2, nil, false}, {0, failure, false},
	} {
		var reader api.Following = relations.CountMembership(func(received context.Context, viewer, target string) (int64, error) {
			if ctx != received || viewer != "viewer" || target != "author" {
				t.Fatal("changed query direction or context")
			}
			return test.n, test.err
		})
		got, err := reader.IsFollowing(ctx, "viewer", "author")
		if got != test.want || err != test.err {
			t.Fatalf("%d links: following=%v err=%v", test.n, got, err)
		}
	}
}
