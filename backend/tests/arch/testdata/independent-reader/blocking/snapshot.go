package blocking

import (
	"context"
	"encoding/json"
	"os"
	"sort"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
)

type SnapshotInput struct{ Path string }

func LoadSnapshot(ctx context.Context, s config.Section) (string, error) {
	path, _ := s.Lookup("READER_SNAPSHOT_FILE")
	return path, ctx.Err()
}

type fileStore struct {
	api.Store
	path string
}

func BindSnapshot(in SnapshotInput) (result api.Store, err error) {
	return fileStore{path: in.Path}, nil
}

func (s fileStore) List(ctx context.Context, q api.ListQuery) ([]api.Rule, int64, error) {
	var doc struct {
		Blocks []struct {
			ID, Owner, Kind, Value string
			Created                int64
		}
		Users, Tags map[string]string
	}
	raw, err := os.ReadFile(s.path)
	if err != nil {
		return nil, 0, err
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, 0, err
	}
	var rows []api.Rule
	for _, r := range doc.Blocks {
		if r.Owner != q.ActorAccountID {
			continue
		}
		if r.Kind == "block" {
			r.Kind = api.KindUser
		}
		if q.Kind != "" && q.Kind != r.Kind {
			continue
		}
		item := api.Rule{RuleID: r.ID, Kind: r.Kind, CreatedAt: r.Created, Value: r.Value}
		switch r.Kind {
		case api.KindUser:
			item.TargetUsername = doc.Users[r.Value]
		case api.KindTag:
			item.TagID, err = strconv.ParseInt(r.Value, 10, 64)
			if err != nil {
				return nil, 0, err
			}
			item.TagName = doc.Tags[r.Value]
		}
		rows = append(rows, item)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].CreatedAt == rows[j].CreatedAt {
			return rows[i].RuleID < rows[j].RuleID
		}
		return rows[i].CreatedAt > rows[j].CreatedAt
	})
	start := min(len(rows), (q.Page-1)*q.PageSize)
	return rows[start:min(len(rows), start+q.PageSize)], int64(len(rows)), ctx.Err()
}
