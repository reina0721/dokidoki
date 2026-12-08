package readmodel

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"os"
	"slices"
	"sort"
)

type SnapshotInput struct{ Path string }
type SnapshotOutputs struct{ Following, Videos, People, Groups *Reader }
type Reader struct{ path string }
type video struct {
	ID, Date, UID int64
	Owner, Title  string
	Pending       bool
}
type document struct {
	Rows    []video
	Authors []string
	Groups  map[string][]string
	People  map[string]string
}

func LoadSnapshot(ctx context.Context, s config.Section) (string, error) {
	path, _ := s.Lookup("READER_SNAPSHOT_FILE")
	return path, ctx.Err()
}
func BindSnapshot(in SnapshotInput) (result SnapshotOutputs, err error) {
	s := &Reader{in.Path}
	return SnapshotOutputs{s, s, s, s}, nil
}
func (r *Reader) load() (doc document, err error) {
	raw, err := os.ReadFile(r.path)
	if err != nil {
		return doc, err
	}
	err = json.Unmarshal(raw, &doc)
	return
}

type card = struct {
	AccountID                                     string
	UID                                           int64
	Username, Nickname, Avatar, Signature, Gender string
}
type item = struct {
	VideoUUID                          string
	VideoID                            int64
	Title, Cover, Description          string
	Duration                           float64
	UploadedAt, EditedAt, WatchedCount int64
	AuthorAccountID                    string
	AuthorUID                          int64
}

func (r *Reader) FollowingAuthors(ctx context.Context, owner string) ([]string, error) {
	if owner != "reader" {
		return nil, ctx.Err()
	}
	doc, err := r.load()
	return doc.Authors, err
}
func (r *Reader) GroupAuthors(ctx context.Context, owner, group string) ([]string, error) {
	if owner != "reader" {
		return nil, ctx.Err()
	}
	doc, err := r.load()
	return doc.Groups[group], err
}
func (r *Reader) BatchByAccountIDs(_ context.Context, ids []string) (map[string]card, error) {
	doc, err := r.load()
	out := map[string]card{}
	for _, v := range doc.Rows {
		if name := doc.People[v.Owner]; name != "" && slices.Contains(ids, v.Owner) {
			out[v.Owner] = card{AccountID: v.Owner, UID: v.UID, Username: name}
		}
	}
	return out, err
}
func (r *Reader) BatchByUIDs(ctx context.Context, ids []int64) (map[int64]card, error) {
	doc, err := r.load()
	out := map[int64]card{}
	for _, v := range doc.Rows {
		if name := doc.People[v.Owner]; name != "" && slices.Contains(ids, v.UID) {
			out[v.UID] = card{AccountID: v.Owner, UID: v.UID, Username: name}
		}
	}
	return out, err
}
func (r *Reader) PageByAuthors(ctx context.Context, ids []string, page, size int) ([]item, int64, error) {
	return r.PageByAuthorsFiltered(ctx, ids, nil, page, size)
}
func (r *Reader) PageByAuthorsFiltered(ctx context.Context, ids []string, _ []int64, page, size int) ([]item, int64, error) {
	doc, err := r.load()
	if err != nil {
		return nil, 0, err
	}
	var rows []item
	for _, v := range doc.Rows {
		if v.Pending || !slices.Contains(ids, v.Owner) {
			continue
		}
		rows = append(rows, item{VideoUUID: fmt.Sprint("video-", v.ID), VideoID: v.ID, AuthorAccountID: v.Owner, AuthorUID: v.UID, Title: v.Title, UploadedAt: v.Date})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].UploadedAt == rows[j].UploadedAt {
			return rows[i].VideoID > rows[j].VideoID
		}
		return rows[i].UploadedAt > rows[j].UploadedAt
	})
	off := min(len(rows), (page-1)*size)
	return rows[off:min(off+size, len(rows))], int64(len(rows)), ctx.Err()
}
func (r *Reader) CursorByAuthors(context.Context, []string, []int64, int64, int64, bool, int) ([]item, bool, error) {
	return nil, false, fmt.Errorf("unexpected cursor request")
}
