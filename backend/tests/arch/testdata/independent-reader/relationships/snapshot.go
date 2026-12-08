package relationships

import (
	"context"
	"encoding/json"
	"os"
	"sort"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/api"
)

type SnapshotInput struct{ Path string }
type fileStore struct {
	api.Store
	path string
}
type snapshot struct {
	Accounts         map[int64]string
	PrivateFollowing string
	Edges            []struct {
		From, To string
		At       int64
	}
	Cards []struct {
		ID, Name, Nickname, Signature string
		UID                           int64
	}
}

func LoadSnapshot(ctx context.Context, s config.Section) (string, error) {
	path, _ := s.Lookup("READER_SNAPSHOT_FILE")
	return path, ctx.Err()
}
func BindSnapshot(in SnapshotInput) (result api.Store, err error) {
	return fileStore{path: in.Path}, nil
}
func (s fileStore) load(uid int64) (snapshot, string, error) {
	var data snapshot
	raw, err := os.ReadFile(s.path)
	if err != nil {
		return data, "", err
	}
	if err = json.Unmarshal(raw, &data); err != nil {
		return data, "", err
	}
	id, found := data.Accounts[uid]
	if !found {
		return data, "", api.ErrTargetNotFound
	}
	return data, id, nil
}

func (s fileStore) Stats(ctx context.Context, uid int64, viewer string) (api.Stats, error) {
	data, id, err := s.load(uid)
	if err != nil {
		return api.Stats{}, err
	}
	stats := api.Stats{UID: uid}
	for _, edge := range data.Edges {
		if edge.From == id {
			stats.FollowingCount++
			if edge.To == viewer {
				stats.IsFollowedBy = true
			}
		}
		if edge.To == id {
			stats.FollowersCount++
			if edge.From == viewer {
				stats.IsFollowing = true
				stats.RelationType = api.RelationNormal
			}
		}
	}
	stats.IsMutual = stats.IsFollowing && stats.IsFollowedBy
	return stats, ctx.Err()
}
func (s fileStore) ListFollowing(ctx context.Context, q api.PageQuery) ([]api.RelationUser, int64, error) {
	return s.page(ctx, q, true)
}
func (s fileStore) ListFollowers(ctx context.Context, q api.PageQuery) ([]api.RelationUser, int64, error) {
	return s.page(ctx, q, false)
}
func (s fileStore) page(ctx context.Context, q api.PageQuery, following bool) ([]api.RelationUser, int64, error) {
	data, id, err := s.load(q.TargetUID)
	if err != nil {
		return nil, 0, err
	}
	if following && id == data.PrivateFollowing && q.ViewerAccountID != id {
		return nil, 0, api.ErrPrivacyRestricted
	}
	cards := map[string]api.RelationUser{}
	for _, c := range data.Cards {
		cards[c.ID] = api.RelationUser{UID: c.UID, Username: c.Name, Nickname: c.Nickname, Signature: c.Signature}
	}
	var rows []api.RelationUser
	for _, edge := range data.Edges {
		owner, peer := edge.From, edge.To
		if !following {
			owner, peer = peer, owner
		}
		if owner != id {
			continue
		}
		item := cards[peer]
		item.AccountID = peer
		item.FollowedAt = edge.At
		rows = append(rows, item)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].FollowedAt > rows[j].FollowedAt })
	start := min(len(rows), (q.Page-1)*q.PageSize)
	return rows[start:min(len(rows), start+q.PageSize)], int64(len(rows)), ctx.Err()
}
