package store

import (
	"context"
	"strconv"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/list"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/readplan"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestBlockPageReadCapacity(t *testing.T) {
	f := readplan.New(t)
	a := mongoadapters.ForDatabase(f.DB)
	f.Seed(t, "blocklists", 2048, func(i int) bson.M {
		return bson.M{"operatorUUID": strconv.Itoa(i % 8), "type": "block", "value": strconv.Itoa(i), "createDateTime": i}
	})
	f.Seed(t, "user-infos", 1, func(int) bson.M { return bson.M{"UUID": "824", "username": "fixture"} })
	if err := a.EnsureUniqueFields(f.Context, f.DB.Collection("user-infos"), "UUID"); err != nil {
		t.Fatal(err)
	}
	if err := a.EnsureIndexes(f.Context, f.DB.Collection("blocklists"), false, []string{"createDateTime"}, []string{"operatorUUID", "type", "value"}); err != nil {
		t.Fatal(err)
	}
	if err := a.EnsureReadProjection(f.Context, f.DB, "profile_community_v1", "user-infos", "UUID", "uid", "username", "userNickname", "avatar"); err != nil {
		t.Fatal(err)
	}
	reader := Blocks{DB: a, Adapters: a, Profiles: capacitySource{}}
	page := func(n int64) readplan.Read {
		return func(ctx context.Context) (readplan.Result, error) {
			rows, total, err := reader.List(ctx, "0", list.BlockListQuery{Type: "block", Page: n, PageSize: 8})
			return readplan.Result{Rows: rows, Total: total}, err
		}
	}
	old := f.Measure(t, "block.deep.old", page(20))
	first := f.Measure(t, "block.first.old", page(1))
	if err := EnsureBlockIndexes(f.Context, f.DB, a); err != nil {
		t.Fatal(err)
	}
	current := f.Measure(t, "block.deep.current", page(20))
	head := f.Measure(t, "block.first.current", page(1))
	if current.Total != 256 || len(current.Rows) != 8 || current.Rows[0]["value"] != "824" || current.Rows[0]["username"] != "fixture" {
		t.Fatal("block count, sort or join")
	}
	f.Compare(t, old, current, 2, 24, 450)
	f.Compare(t, first, head, 2, 24, 280)
	f.Cancel(t, page(20))
}

type capacitySource struct{}

func (capacitySource) CommunityProfileSourceV1() string { return "profile_community_v1" }
