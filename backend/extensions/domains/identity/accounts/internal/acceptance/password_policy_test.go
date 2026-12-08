package acceptance_test

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/credentials"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
)

func TestPasswordPolicyCanRollBackWithoutRewritingOldOrNewHashes(t *testing.T) {
	ctx := t.Context()
	dataDir := t.TempDir()
	const email = "cost@example.test"
	const id = "0194a1b2-0000-7000-8000-000000000099"
	light, err := credentials.NewPasswords(credentials.PasswordSettings{MemoryKiB: 1024, Time: 1, Threads: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := light.Hash(ctx, "previous")
	if err != nil {
		t.Fatal(err)
	}
	site, stop := fixtures.OpenZeroConfig(t, "dev", map[string]string{
		"DATA_DIR":                        dataDir,
		"ACCOUNTS_PASSWORD_MEMORY_KIB":    "2048",
		"ACCOUNTS_PASSWORD_TIME":          "2",
		"ACCOUNTS_PASSWORD_THREADS":       "1",
		"ACCOUNTS_PASSWORD_MAX_IN_FLIGHT": "1",
	})
	store := site.DataStore(t)
	users := store.Collection("user-auths")
	if err := users.InsertOne(ctx, datastore.Document{
		"UUID":              id,
		"uid":               int64(6),
		"email":             email,
		"emailLowerCase":    email,
		"passwordHashHash":  stored,
		"token":             "original",
		"authenticatorType": "none",
	}); err != nil {
		t.Fatal(err)
	}
	fetch := func() datastore.Document {
		t.Helper()
		var doc datastore.Document
		if err := users.FindOne(ctx, datastore.Eq("UUID", id), datastore.FindOneOptions{}, &doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}
	seedProof := func(code string) {
		t.Helper()
		if err := store.Collection("general-email-verification-codes").InsertOne(ctx, datastore.Document{
			"email":                   email,
			"emailLowerCase":          email,
			"exclusive":               "forgot-password",
			"verificationCode":        code,
			"verificationCreatedDate": time.Now().UnixMilli(),
			"used":                    false,
			"totalVerifierTimesToday": 0,
			"totalCreateTimesToday":   1,
		}); err != nil {
			t.Fatal(err)
		}
	}
	post := func(srv *fixtures.Server, path string, body string, cookies int) {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var reply struct {
			Data map[string]any `json:"data"`
		}
		if err := json.NewDecoder(res.Body).Decode(&reply); err != nil || res.StatusCode != 200 || reply.Data == nil || len(res.Cookies()) != cookies {
			t.Fatalf("unexpected %s response status=%d cookies=%d err=%v", path, res.StatusCode, len(res.Cookies()), err)
		}
	}
	readOnlyLogin := func(srv *fixtures.Server, pw string) {
		t.Helper()
		before := fetch()
		post(srv, "/api/v1/auth/login", `{"email":"cost@example.test","password":"`+pw+`"}`, 1)
		if !reflect.DeepEqual(before, fetch()) {
			t.Fatal("login mutated user-auths credentials")
		}
	}
	func() {
		defer stop()
		readOnlyLogin(site, "previous")
		seedProof("123456")
		post(site, "/api/v1/auth/password-reset", `{"email":"cost@example.test","newPassword":"updated","verificationCode":"123456"}`, 0)
		value, _ := fetch()["passwordHashHash"].(string)
		if !strings.Contains(value, "m=2048,t=2,p=1") {
			t.Fatalf("selected Argon2id params not applied: %s", value)
		}
		readOnlyLogin(site, "updated")
	}()
	rolled, stopRolled := fixtures.OpenZeroConfig(t, "dev", map[string]string{"DATA_DIR": dataDir})
	defer stopRolled()
	readOnlyLogin(rolled, "updated")
}
