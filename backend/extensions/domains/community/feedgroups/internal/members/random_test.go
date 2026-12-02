package members

import (
	"bytes"
	"context"
	"testing"

	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/http"
)

type groupCreation struct {
	Store
	ids []string
}

func (s *groupCreation) Create(_ context.Context, owner, id, name, cover string, members []float64) error {
	s.ids = append(s.ids, id)
	return nil
}

func TestGroupUUIDFromInstanceReader(t *testing.T) {
	db := &groupCreation{}
	action := Actions{Store: db, Random: bytes.NewReader(make([]byte, 31))}
	for i := 0; i < 2; i++ {
		reply := action.Change(t.Context(), httpapi.GroupCreate, "owner", httpapi.FeedGroupInput{})
		if reply.Success != (i == 0) || (i == 1 && reply.Message != "创建动态分组时出错：未知原因。") {
			t.Fatal("creation result", i, reply)
		}
	}
	if len(db.ids) != 1 || db.ids[0] != "00000000-0000-4000-8000-000000000000" {
		t.Fatal("unexpected writes", db.ids)
	}
}
