package settings

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/identity"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
)

type storage struct {
	saved profile.Fields
	uid   int64
}

func (s *storage) Settings(context.Context, string) (profile.Fields, error) { return nil, nil }
func (s *storage) SaveSettings(_ context.Context, _ string, uid int64, patch profile.Fields) error {
	s.saved, s.uid = patch, uid
	return nil
}
func (s *storage) ProfileAccount(_ context.Context, sub identity.Subject, _ string) (string, int64, error) {
	return "owner", *sub.UID, nil
}
func TestSettingsPatchKeepsHistoricalSpellingAndOmitsStorageIDsFromReply(t *testing.T) {
	db := new(storage)
	s := Service{Store: db, Accounts: db}
	raw := profile.Fields{"devMode": "yes", "userPrivaryVisibilitiesSetting": []any{map[string]any{"privaryId": "privary.age", "visibilitiesType": "hidden"}}}
	out := s.UpdateSettings(t.Context(), 9, "valid", raw)
	if out.Code != profile.SettingsUpdated || db.uid != 9 || out.Document["devMode"] != true || out.Document["uid"] != nil || out.Document["editDateTime"] == nil {
		t.Fatal(out)
	}
	item := out.Document["userPrivaryVisibilitiesSetting"].([]map[string]any)[0]
	if item["_id"] != nil || db.saved["userPrivaryVisibilitiesSetting"].([]map[string]any)[0]["_id"] != nil {
		t.Fatal(item, db.saved)
	}
	db.saved = nil
	raw["userPrivaryVisibilitiesSetting"] = []any{map[string]any{"privaryId": "privacy.age"}}
	if out := s.UpdateSettings(t.Context(), 9, "valid", raw); out.Code == profile.SettingsUpdated || db.saved != nil {
		t.Fatal(out)
	}
}
