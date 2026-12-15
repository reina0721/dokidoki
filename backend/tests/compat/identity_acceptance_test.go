package compat_test

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/identityhttp"
	"golang.org/x/crypto/argon2"
)

func testArgon2idHash(t *testing.T, value string, mem, iterations uint32, threads uint8) string {
	t.Helper()
	var salt [16]byte
	if _, err := rand.Read(salt[:]); err != nil {
		t.Fatal(err)
	}
	key := argon2.IDKey([]byte(value), salt[:], iterations, mem, threads, 32)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, mem, iterations, threads,
		base64.RawStdEncoding.EncodeToString(salt[:]),
		base64.RawStdEncoding.EncodeToString(key),
	)
}

func verifyArgon2idPHC(t *testing.T, phc, plain string) {
	t.Helper()
	parts := strings.Split(phc, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		t.Fatalf("invalid Argon2id PHC string: %q", phc)
	}
	var mem, iter uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &mem, &iter, &threads); err != nil {
		t.Fatalf("parse Argon2id params %q: %v", parts[3], err)
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		t.Fatalf("decode Argon2id salt: %v", err)
	}
	wantKey, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		t.Fatalf("decode Argon2id hash: %v", err)
	}
	gotKey := argon2.IDKey([]byte(plain), salt, iter, mem, threads, uint32(len(wantKey)))
	if subtle.ConstantTimeCompare(gotKey, wantKey) != 1 {
		t.Fatalf("stored Argon2id hash did not verify for expected plaintext")
	}
}

func TestAccountHTTPFullSite(t *testing.T) {
	ctx := t.Context()
	client := identityhttp.Start(t, ctx)
	store := client.Store()
	send := func(method, path, body, cookie string) (int, map[string]any, []*http.Cookie) {
		t.Helper()
		res, err := client.Send(method, path, body, cookie)
		if err != nil {
			t.Fatal(err)
		}
		var parsed map[string]any
		if len(res.Body) > 0 {
			_ = json.Unmarshal(res.Body, &parsed)
		}
		return res.Code, parsed, res.Cookies
	}
	collection := store.Collection("user-auths")
	proof := func(coll, field, key, purpose, code string) {
		t.Helper()
		row := datastore.Document{
			field:                     key,
			"exclusive":               purpose,
			"verificationCode":        code,
			"verificationCreatedDate": time.Now().UnixMilli(),
			"used":                    false,
			"totalVerifierTimesToday": 0,
			"totalCreateTimesToday":   1,
		}
		if field == "emailLowerCase" {
			row["email"] = key
		}
		if _, err := store.Collection(coll).ReplaceOne(ctx, datastore.Eq(field, key), row, true); err != nil {
			t.Fatal(err)
		}
	}
	const invite = "INV1-A001-B002"
	const email = "Member@example.test"
	const general = "general-email-verification-codes"
	const bound = "general-2fa-email-verification-codes"
	if err := store.Collection("user-invitation-codes").InsertOne(ctx, datastore.Document{
		"invitationCode": invite,
		"creatorUid":     int64(0),
		"disabled":       false,
	}); err != nil {
		t.Fatal(err)
	}
	proof(general, "emailLowerCase", strings.ToLower(email), "registration", "123456")
	req := `{"email":"` + email + `","username":"member","verificationCode":"123456","password":"first-password","passwordHint":"hint","invitationCode":"` + invite + `"}`
	status, reply, sets := send("POST", "/api/v1/auth/register", req, "")
	if status != 201 || len(sets) != 1 || sets[0].Name != "dokidoki_session" {
		t.Fatalf("registration status=%d cookies=%d body=%v", status, len(sets), reply)
	}
	data := reply["data"].(map[string]any)
	accountID := data["accountId"].(string)
	sessionCookie := sets[0].Name + "=" + sets[0].Value
	for _, name := range []string{"user-auths", "user-settings", "user-infos"} {
		if n, err := store.Collection(name).Count(ctx, datastore.And(datastore.Eq("UUID", accountID), datastore.Eq("uid", int64(1)))); err != nil || n != 1 {
			t.Fatalf("missing %s: count=%d err=%v", name, n, err)
		}
	}
	status, reply, _ = send("GET", "/api/v1/accounts/availability?email=MEMBER%40example.test", "", "")
	if status != 200 || reply["data"].(map[string]any)["available"] != false {
		t.Fatalf("availability mismatch: status=%d body=%v", status, reply)
	}
	status, reply, _ = send("GET", "/api/v1/auth/session", "", sessionCookie)
	if status != 200 || reply["data"].(map[string]any)["authenticated"] != true {
		t.Fatalf("session status failed: %d %v", status, reply)
	}
	status, _, sets = send("POST", "/api/v1/auth/login", `{"email":"`+email+`","password":"wrong"}`, "")
	if status != 401 || len(sets) != 0 {
		t.Fatalf("wrong password status=%d cookies=%d", status, len(sets))
	}
	var account struct {
		Password string `store:"passwordHashHash"`
	}
	if err := collection.FindOne(ctx, datastore.Eq("UUID", accountID), datastore.FindOneOptions{}, &account); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(account.Password, "$argon2id$v=19$") {
		t.Fatalf("expected Argon2id hash, got %s", account.Password)
	}
	verifyArgon2idPHC(t, account.Password, "first-password")

	proof(bound, "uuid", accountID, "update-email", "111111")
	proof(general, "emailLowerCase", "new@example.test", "update-email", "222222")
	status, _, _ = send("PATCH", "/api/v1/me/email", `{"oldEmail":"Member@example.test","newEmail":"new@example.test","password":"first-password","oldVerificationCode":"111111","newVerificationCode":"222222"}`, sessionCookie)
	if status != 200 {
		t.Fatalf("email change failed: %d", status)
	}
	proof(bound, "uuid", accountID, "update-password", "333333")
	status, _, _ = send("PATCH", "/api/v1/me/password", `{"oldPassword":"first-password","newPassword":"next-password","verificationCode":"333333"}`, sessionCookie)
	if status != 200 {
		t.Fatalf("password change failed: %d", status)
	}
	proof(general, "emailLowerCase", "new@example.test", "forgot-password", "444444")
	status, _, _ = send("POST", "/api/v1/auth/password-reset", `{"email":"new@example.test","newPassword":"last-password","verificationCode":"444444"}`, "")
	if status != 200 {
		t.Fatalf("password reset failed: %d", status)
	}
	status, reply, _ = send("GET", "/api/v1/auth/session", "", sessionCookie)
	if status != 200 || reply["data"].(map[string]any)["authenticated"] != false {
		t.Fatalf("password reset did not revoke existing session: %v", reply)
	}
}

func TestUserBrowserLifecycle(t *testing.T) {
	d := fixtures.NewBrowserClient(t)
	const email = "Reader@example.test"
	now := time.Now().UnixMilli()
	const invitation = "INV1-AB24-CD68"
	if err := d.Store.Collection("user-invitation-codes").InsertOne(t.Context(), datastore.Document{
		"creatorUUID":        "existing",
		"creatorUid":         int64(919),
		"invitationCode":     invitation,
		"disabled":           false,
		"generationDateTime": now,
		"editDateTime":       now,
		"createDateTime":     now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := d.Store.Collection("general-email-verification-codes").InsertOne(t.Context(), datastore.Document{
		"email":                   email,
		"emailLowerCase":          "reader@example.test",
		"exclusive":               "registration",
		"verificationCreatedDate": now,
		"verificationCode":        "001234",
		"used":                    false,
		"totalCreateTimesToday":   1,
		"totalVerifierTimesToday": 0,
	}); err != nil {
		t.Fatal(err)
	}
	reg := d.Call("POST", "/api/v1/auth/register", map[string]any{"email": email, "username": "reader", "password": "browser-test-password", "verificationCode": "001234", "invitationCode": invitation})
	if reg["data"] == nil || d.Cookie("dokidoki_session") == "" {
		t.Fatalf("registration did not issue single session cookie: %v", reg)
	}
	session := d.Call("GET", "/api/v1/auth/session", nil)
	if session["data"].(map[string]any)["authenticated"] != true {
		t.Fatalf("session not authenticated: %v", session)
	}
	d.Call("POST", "/api/v1/auth/logout", nil)
	if d.Cookie("dokidoki_session") != "" {
		t.Fatal("logout did not clear dokidoki_session cookie")
	}
	session = d.Call("GET", "/api/v1/auth/session", nil)
	if session["data"].(map[string]any)["authenticated"] != false {
		t.Fatalf("revoked session remained authenticated: %v", session)
	}
	logged := d.Call("POST", "/api/v1/auth/login", map[string]string{"email": email, "password": "browser-test-password"})
	if logged["data"] == nil || d.Cookie("dokidoki_session") == "" {
		t.Fatalf("login did not issue session cookie: %v", logged)
	}
}

func TestPasswordPolicyCanRollBackWithoutRewritingOldOrNewHashes(t *testing.T) {
	ctx := t.Context()
	dataDir := t.TempDir()
	const email = "cost@example.test"
	const id = "0194a1b2-0000-7000-8000-000000000099"
	stored := testArgon2idHash(t, "previous", 1024, 1, 1)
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

func TestInvitationHTTPFullSite(t *testing.T) {
	ctx := t.Context()
	client := identityhttp.Start(t, ctx)
	store := client.Store()
	const accountID = "0194a1b2-0000-7000-8000-000000000009"
	const rawToken = "inv-test-session-token"
	sum := sha256.Sum256([]byte(rawToken))
	const cookie = "dokidoki_session=" + rawToken
	now := time.Now().UnixMilli()
	if err := store.Collection("user-auths").InsertOne(ctx, datastore.Document{
		"uid":                int64(9),
		"UUID":               accountID,
		"token":              "credential",
		"userCreateDateTime": now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Collection("user_sessions").InsertOne(ctx, datastore.Document{
		"sessionId":  "0194a1b2-0000-7000-8000-000000000010",
		"accountId":  accountID,
		"uid":        int64(9),
		"tokenHash":  hex.EncodeToString(sum[:]),
		"createdAt":  now,
		"lastSeenAt": now,
		"expiresAt":  now + int64(time.Hour/time.Millisecond),
	}); err != nil {
		t.Fatal(err)
	}
	res, err := client.Send(http.MethodPost, "/api/v1/me/invitations", "", cookie)
	if err != nil || res.Code != http.StatusTooManyRequests {
		t.Fatalf("new account cooldown expected 429, got %d err=%v body=%s", res.Code, err, res.Body)
	}
	if _, err := store.Collection("user-auths").UpdateOne(
		ctx,
		datastore.Eq("UUID", accountID),
		datastore.NewMutation().Set("userCreateDateTime", time.Now().Add(-8*24*time.Hour).UnixMilli()),
		false,
	); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	output := make(chan identityhttp.Response, 2)
	for range 2 {
		wg.Go(func() {
			w, err := client.Send(http.MethodPost, "/api/v1/me/invitations", "", cookie)
			if err != nil {
				t.Error(err)
				return
			}
			output <- w
		})
	}
	wg.Wait()
	close(output)
	created, throttled := 0, 0
	for r := range output {
		switch r.Code {
		case http.StatusCreated:
			created++
		case http.StatusTooManyRequests:
			throttled++
		default:
			t.Fatalf("unexpected concurrent status %d: %s", r.Code, r.Body)
		}
	}
	if created != 1 || throttled != 1 {
		t.Fatalf("expected 1 created and 1 throttled, got %d / %d", created, throttled)
	}
	listRes, err := client.Send(http.MethodGet, "/api/v1/me/invitations", "", cookie)
	var envelope struct {
		Data []map[string]any `json:"data"`
	}
	if err != nil || listRes.Code != http.StatusOK || json.Unmarshal(listRes.Body, &envelope) != nil || len(envelope.Data) != 1 {
		t.Fatalf("unexpected list response: %d %s err=%v", listRes.Code, listRes.Body, err)
	}
}

func TestInvitationOriginChecksOnlyLockedIssuerAndRestoresPreimage(t *testing.T) {
	ctx := t.Context()
	site := fixtures.StartZeroConfig(t, "dev", map[string]string{
		"ADMISSION_ENFORCE_ORIGIN":  "guarded",
		"ADMISSION_ALLOWED_ORIGINS": "https://issuer.example.test",
	})
	store := site.DataStore(t)
	const rawToken = "origin-test-session"
	sum := sha256.Sum256([]byte(rawToken))
	now := time.Now().UnixMilli()
	if err := store.Collection("user-auths").InsertOne(ctx, datastore.Document{
		"UUID":               "member",
		"uid":                int64(9),
		"userCreateDateTime": time.Now().Add(-9 * 24 * time.Hour).UnixMilli(),
		"editDateTime":       int64(47),
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Collection("user_sessions").InsertOne(ctx, datastore.Document{
		"sessionId":  "0194a1b2-0000-7000-8000-000000000022",
		"accountId":  "member",
		"uid":        int64(9),
		"tokenHash":  hex.EncodeToString(sum[:]),
		"createdAt":  now,
		"lastSeenAt": now,
		"expiresAt":  now + int64(time.Hour/time.Millisecond),
	}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		origin, token string
		wantStatus    int
		count         int64
	}{
		{"https://issuer.example.test", "stale", http.StatusUnauthorized, 0},
		{"https://different.example.test", rawToken, http.StatusForbidden, 0},
		{"https://issuer.example.test", rawToken, http.StatusCreated, 1},
	} {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, site.URL+"/api/v1/me/invitations", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", tc.origin)
		req.AddCookie(&http.Cookie{Name: "dokidoki_session", Value: tc.token})
		res, err := site.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != tc.wantStatus {
			t.Fatalf("origin=%s status=%d want %d", tc.origin, res.StatusCode, tc.wantStatus)
		}
		n, err := store.Collection("user-invitation-codes").Count(ctx, datastore.Eq("creatorUid", int64(9)))
		if err != nil || n != tc.count {
			t.Fatalf("invitation count %d want %d", n, tc.count)
		}
		if err := store.Collection("user-auths").FindOne(
			ctx,
			datastore.And(datastore.Eq("UUID", "member"), datastore.Eq("editDateTime", int64(47))),
			datastore.FindOneOptions{},
			nil,
		); err != nil {
			t.Fatal("transaction did not restore its issuer preimage")
		}
	}
}
