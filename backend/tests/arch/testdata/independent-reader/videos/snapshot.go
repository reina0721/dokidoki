package videos

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"sort"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/shortcode"
)

type SnapshotInput struct{ Path string }
type fileStore struct {
	api.Store
	path string
}
type rows struct {
	Videos []struct {
		Key, Author, Title string
		ID, UID            int64
		Pending            bool
	}
	Users, Blocks map[string]string
}

func LoadSnapshot(ctx context.Context, s config.Section) (string, error) {
	p, _ := s.Lookup("READER_SNAPSHOT_FILE")
	return p, ctx.Err()
}

type SnapshotCards interface{ httpapi.ProfileCards }
type SnapshotRelations interface{ httpapi.BlockRelations }
type SnapshotFollowing interface{ httpapi.Following }

type SnapshotOutput struct {
	Videos    api.Store
	Cards     SnapshotCards
	Relations SnapshotRelations
	Following SnapshotFollowing
}

func BindSnapshot(in SnapshotInput) (result SnapshotOutput, err error) {
	s := &fileStore{path: in.Path}
	return SnapshotOutput{Videos: s, Cards: s, Relations: s, Following: s}, nil
}
func (s *fileStore) load() (rows, error) {
	var r rows
	raw, err := os.ReadFile(s.path)
	if err != nil {
		return r, err
	}
	err = json.Unmarshal(raw, &r)
	return r, err
}
func (s *fileStore) list(ctx context.Context, pending bool) ([]api.Video, error) {
	data, err := s.load()
	if err != nil {
		return nil, err
	}
	var out []api.Video
	for _, v := range data.Videos {
		if v.Pending && !pending {
			continue
		}
		status := api.StatusPublished
		if v.Pending {
			status = api.StatusPending
		}
		code, err := shortcode.Encode(v.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, api.Video{VideoID: v.ID, VideoUUID: v.Key, ShortCode: code, Title: v.Title, AuthorAccountID: v.Author, AuthorUID: v.UID, Status: status, Visibility: api.VisibilityPublic, AgeRating: "all", Format: api.FormatStandard, CommentPolicy: api.CommentPolicy{Mode: api.CommentPolicyOpen}, UploadedAt: v.ID * 1000, TagIDs: []int64{}, Parts: []api.VideoPart{}})
	}
	return out, ctx.Err()
}
func (s *fileStore) GetByRef(ctx context.Context, ref string, pending bool) (api.Video, error) {
	videos, err := s.list(ctx, pending)
	if err != nil {
		return api.Video{}, err
	}
	for _, v := range videos {
		if ref == strconv.FormatInt(v.VideoID, 10) || ref == v.ShortCode || ref == v.VideoUUID {
			return v, nil
		}
	}
	return api.Video{}, api.ErrNotFound
}
func (s *fileStore) ListPublished(ctx context.Context, q api.ListQuery) ([]api.Video, int64, error) {
	videos, err := s.list(ctx, false)
	if err != nil {
		return nil, 0, err
	}
	out := slices.DeleteFunc(videos, func(v api.Video) bool {
		return q.AuthorUID != nil && *q.AuthorUID != v.AuthorUID || q.CandidateIDs != nil && !slices.Contains(q.CandidateIDs, v.VideoID) || slices.Contains(q.BlockedAuthors, v.AuthorAccountID)
	})
	sort.Slice(out, func(i, j int) bool { return out[i].UploadedAt > out[j].UploadedAt })
	start := min(len(out), (q.Page-1)*q.PageSize)
	return out[start:min(start+q.PageSize, len(out))], int64(len(out)), ctx.Err()
}
func (s *fileStore) BatchByAccountIDs(ctx context.Context, ids []string) (map[string]httpapi.ProfileCard, error) {
	data, err := s.load()
	if err != nil {
		return nil, err
	}
	out := map[string]httpapi.ProfileCard{}
	for _, v := range data.Videos {
		if name, ok := data.Users[v.Author]; ok && slices.Contains(ids, v.Author) {
			out[v.Author] = httpapi.ProfileCard{AccountID: v.Author, UID: v.UID, Username: name}
		}
	}
	return out, ctx.Err()
}
func (s *fileStore) BatchByUIDs(ctx context.Context, ids []int64) (map[int64]httpapi.ProfileCard, error) {
	data, err := s.load()
	if err != nil {
		return nil, err
	}
	out := map[int64]httpapi.ProfileCard{}
	for _, v := range data.Videos {
		if name, ok := data.Users[v.Author]; ok && slices.Contains(ids, v.UID) {
			out[v.UID] = httpapi.ProfileCard{AccountID: v.Author, UID: v.UID, Username: name}
		}
	}
	return out, ctx.Err()
}
func (s *fileStore) BlockRelations(ctx context.Context, viewer, target string, _ int64) (bool, bool, bool, error) {
	data, err := s.load()
	if err != nil {
		return false, false, false, err
	}
	return data.Blocks[viewer] == target, data.Blocks[target] == viewer, false, ctx.Err()
}
func (s *fileStore) IsFollowing(ctx context.Context, _, _ string) (bool, error) {
	return false, ctx.Err()
}
