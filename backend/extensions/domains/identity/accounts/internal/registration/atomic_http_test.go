package registration_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestFullSiteRegistrationRollsBackProfileAndSettingsConflicts(t *testing.T) {
	ctx := t.Context()
	server := fixtures.StartZeroConfig(t, "dev", nil)
	store := datastoretest.OpenEndpoint(t, "domains.accounts", storage.Endpoint{
		ID:       "fixture_sqlite_data",
		Driver:   "sqlite",
		Kind:     storage.KindRelational,
		Locality: storage.LocalityEmbeddedLocal,
		Path:     filepath.Join(server.DataDir, "data.db"),
	})
	const invite = "KIRA-C001-D002"
	insert := func(name string, row datastore.Document) {
		t.Helper()
		if err := store.Collection(name).InsertOne(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	for i, key := range []string{"profile", "settings", "membera", "memberb"} {
		email := key + "@example.test"
		insert("general-email-verification-codes", datastore.Document{
			"email":                   email,
			"emailLowerCase":          email,
			"exclusive":               "registration",
			"used":                    false,
			"verificationCode":        "123456",
			"verificationCreatedDate": time.Now().Add(-time.Minute).UnixMilli() + int64(i)*1000,
		})
	}
	insert("user-invitation-codes", datastore.Document{"invitationCode": invite, "disabled": false})
	insert("user-infos", datastore.Document{"username": "taken", "uid": int64(100), "UUID": "prior"})
	call := func(key, name string) (bool, string, error) {
		input, err := json.Marshal(map[string]string{
			"email":            key + "@example.test",
			"username":         name,
			"password":         "fixture-password",
			"invitationCode":   invite,
			"verificationCode": "123456",
		})
		if err != nil {
			return false, "", err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+"/api/v1/auth/register", bytes.NewReader(input))
		if err != nil {
			return false, "", err
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := server.Client().Do(req)
		if err != nil {
			return false, "", err
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		if err != nil {
			return false, "", err
		}
		if res.StatusCode == http.StatusCreated {
			return true, "", nil
		}
		var reply struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		err = json.Unmarshal(body, &reply)
		return false, reply.Error.Code, err
	}
	count := func(name string, filter datastore.Filter, want int64) {
		t.Helper()
		n, err := store.Collection(name).Count(ctx, filter)
		if err != nil || n != want {
			t.Fatalf("%s count=%d, want %d; %v", name, n, want, err)
		}
	}
	for _, entry := range []struct{ key, name string }{{"profile", "taken"}, {"settings", "new-profile"}} {
		if entry.key == "settings" {
			// Under monotonic saga UID allocation, the first failed attempt consumed UID 1,
			// so the second attempt receives UID 2.
			insert("user-settings", datastore.Document{"uid": int64(2), "UUID": "reserved-settings"})
		}
		ok, code, err := call(entry.key, entry.name)
		if err != nil || ok || code != "accounts.service_unavailable" {
			t.Fatalf("unexpected %s conflict: %t, %s, %v", entry.key, ok, code, err)
		}
		count("user-auths", datastore.All(), 0)
		count("user-invitation-codes", datastore.And(datastore.Eq("invitationCode", invite), datastore.Eq("assignee", nil)), 1)
		count("user-infos", datastore.Eq("username", "taken"), 1)
		if entry.key == "settings" {
			count("user-infos", datastore.Eq("username", entry.name), 0)
			count("user-settings", datastore.And(datastore.Eq("uid", int64(2)), datastore.Eq("UUID", "reserved-settings")), 1)
		} else {
			count("user-settings", datastore.All(), 0)
		}
		count("general-email-verification-codes", datastore.And(datastore.Eq("emailLowerCase", entry.key+"@example.test"), datastore.Eq("used", true)), 1)
	}
	if _, err := store.EnsureSequenceAtLeast(ctx, "user", 100); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wins := make(chan bool, 2)
	for _, key := range []string{"membera", "memberb"} {
		wg.Go(func() {
			ok, code, err := call(key, key)
			if err != nil || (!ok && code != "accounts.invitation_unavailable") {
				t.Errorf("unexpected contender result: %t %s %v", ok, code, err)
			}
			wins <- ok
		})
	}
	wg.Wait()
	close(wins)
	success := 0
	for win := range wins {
		if win {
			success++
		}
	}
	if success != 1 {
		t.Fatalf("one invitation registered %d accounts", success)
	}
	count("user-auths", datastore.All(), 1)
	count("user-infos", datastore.In("username", []string{"membera", "memberb"}), 1)
	count("user-settings", datastore.Gt("uid", int64(100)), 1)
	count("user-invitation-codes", datastore.And(datastore.Eq("invitationCode", invite), datastore.Gt("assignee", int64(100))), 1)
}
