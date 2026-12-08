package profiles

import (
	"context"
	"encoding/json"
	"os"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/http"
)

type AccountDirectory = httpapi.AccountDirectory
type SnapshotInput struct{ Path string }
type fileStore struct {
	api.Store
	path string
}
type rows struct {
	Accounts []struct {
		ID, Email  string
		UID        int64
		Restricted bool
	}
	People []struct {
		ID, Name string
		UID      int64
	}
	Locales map[string]string
}

func LoadSnapshot(ctx context.Context, s config.Section) (string, error) {
	p, _ := s.Lookup("READER_SNAPSHOT_FILE")
	return p, ctx.Err()
}

type SnapshotOutput struct {
	Operations api.Store
	Names      api.Names
	Accounts   AccountDirectory
}

func BindSnapshot(in SnapshotInput) (result SnapshotOutput, err error) {
	s := &fileStore{path: in.Path}
	return SnapshotOutput{Operations: s, Names: s, Accounts: s}, nil
}

func (s *fileStore) load() (rows, error) {
	var data rows
	raw, err := os.ReadFile(s.path)
	if err != nil {
		return data, err
	}
	err = json.Unmarshal(raw, &data)
	return data, err
}

func (s *fileStore) ByAccountID(ctx context.Context, id string) (httpapi.AccountSummary, bool, error) {
	m, err := s.BatchByAccountIDs(ctx, []string{id})
	r, ok := m[id]
	return r, ok, err
}
func (s *fileStore) ByUID(ctx context.Context, id int64) (httpapi.AccountSummary, bool, error) {
	m, err := s.BatchByUIDs(ctx, []int64{id})
	r, ok := m[id]
	return r, ok, err
}
func (s *fileStore) BatchByAccountIDs(ctx context.Context, ids []string) (map[string]httpapi.AccountSummary, error) {
	data, err := s.load()
	if err != nil {
		return nil, err
	}
	out := map[string]httpapi.AccountSummary{}
	for _, id := range ids {
		for _, a := range data.Accounts {
			if id == a.ID {
				out[id] = httpapi.AccountSummary{AccountID: id, UID: a.UID, Email: a.Email, Roles: []string{}}
			}
		}
	}
	return out, ctx.Err()
}
func (s *fileStore) BatchByUIDs(ctx context.Context, ids []int64) (map[int64]httpapi.AccountSummary, error) {
	data, err := s.load()
	if err != nil {
		return nil, err
	}
	out := map[int64]httpapi.AccountSummary{}
	for _, id := range ids {
		for _, a := range data.Accounts {
			if id == a.UID {
				out[id] = httpapi.AccountSummary{AccountID: a.ID, UID: id, Email: a.Email, Roles: []string{}}
			}
		}
	}
	return out, ctx.Err()
}
func (s *fileStore) NameAvailable(ctx context.Context, name, exclude string) (bool, error) {
	data, err := s.load()
	if err != nil {
		return false, err
	}
	for _, p := range data.People {
		if p.ID != exclude && strings.EqualFold(p.Name, name) {
			return false, nil
		}
	}
	return true, ctx.Err()
}
func (s *fileStore) GetSettings(ctx context.Context, id string) (api.Settings, error) {
	data, err := s.load()
	if err != nil {
		return api.Settings{}, err
	}
	loc := data.Locales[id]
	if loc == "" {
		loc = "en"
	}
	return api.Settings{Locale: loc, Timezone: "UTC", UnitSystem: "metric", ThemeType: "system", InterestTagIDs: []int64{},
		Privacy: api.PrivacySettings{TimelineRange: "all", AllowDirectMessage: "everyone", AllowMention: "everyone", DefaultOriginalImageDownload: "allow", ShowRecentVisitors: "public"}}, ctx.Err()
}
func (s *fileStore) GetMe(ctx context.Context, id string) (api.Profile, api.Settings, error) {
	acc, found, err := s.ByAccountID(ctx, id)
	if err != nil {
		return api.Profile{}, api.Settings{}, err
	}
	if !found {
		return api.Profile{}, api.Settings{}, api.ErrNotFound
	}
	data, err := s.load()
	if err != nil {
		return api.Profile{}, api.Settings{}, err
	}
	p := api.Profile{AccountID: id, UID: acc.UID, Email: acc.Email, Roles: acc.Roles, IsSelf: true, Lifecycle: &api.LifecycleInfo{State: "active"}, TimelineRange: "all"}
	for _, row := range data.People {
		if row.ID == id {
			p.Username = row.Name
			break
		}
	}
	settings, err := s.GetSettings(ctx, id)
	return p, settings, err
}
func (s *fileStore) AdminListUsers(ctx context.Context, q api.AdminUsersQuery) ([]api.Profile, int64, error) {
	data, err := s.load()
	if err != nil {
		return nil, 0, err
	}
	var out []api.Profile
	for _, person := range data.People {
		if q.UID != nil && person.UID != *q.UID {
			continue
		}
		for _, a := range data.Accounts {
			if a.ID != person.ID || q.BlockedOnly && !a.Restricted {
				continue
			}
			out = append(out, api.Profile{AccountID: a.ID, UID: a.UID, Username: person.Name, Email: a.Email, Roles: []string{}})
		}
	}
	start := min((q.Page-1)*q.PageSize, len(out))
	return out[start:min(start+q.PageSize, len(out))], int64(len(out)), ctx.Err()
}
