package history

import (
	"context"
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
	"os"
	"sort"
	"strings"
)

type SnapshotInput struct{ Path string }
type SnapshotOutputs struct {
	Writer api.Writer
	Reader api.Reader
}
type fileStore struct {
	api.Writer
	path string
}

func LoadSnapshot(ctx context.Context, s config.Section) (string, error) {
	path, _ := s.Lookup("READER_SNAPSHOT_FILE")
	return path, ctx.Err()
}
func BindSnapshot(in SnapshotInput) (result SnapshotOutputs, err error) {
	s := fileStore{path: in.Path}
	return SnapshotOutputs{Writer: s, Reader: s}, nil
}
func (s fileStore) List(ctx context.Context, q api.ListQuery) ([]api.Entry, int64, error) {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		return nil, 0, err
	}
	var doc struct {
		Events []api.Entry
		Videos map[string]struct {
			UID   int64
			Title string
		}
		People map[int64]string
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, 0, err
	}
	var rows []api.Entry
	for _, e := range doc.Events {
		if e.AccountID != q.AccountID || q.TargetType != "" && q.TargetType != e.TargetType || !strings.Contains(strings.ToLower(e.Title), strings.ToLower(q.Query)) {
			continue
		}
		if v, ok := doc.Videos[e.TargetID]; ok && e.TargetType == "video" {
			e.Title = v.Title
			e.UploaderUID = v.UID
			e.Uploader = doc.People[v.UID]
		}
		rows = append(rows, e)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].UpdatedAt == rows[j].UpdatedAt {
			return rows[i].TargetID < rows[j].TargetID
		}
		return rows[i].UpdatedAt > rows[j].UpdatedAt
	})
	start := min(len(rows), (q.Page-1)*q.PageSize)
	return rows[start:min(start+q.PageSize, len(rows))], int64(len(rows)), ctx.Err()
}
