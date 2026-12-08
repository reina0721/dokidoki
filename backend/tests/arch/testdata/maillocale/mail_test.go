package maillocale_test

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/integrations/mailreceipt"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type site struct {
	server *fixtures.Server
	db     *mongo.Database
}

type request struct {
	site                     site
	name                     string
	accountUID               int64
	header, locale           string
	explicitEmpty            bool
	oldDuration, newDuration string
}

func (r request) recipient() string { return r.name + "@example.test" }

func (r request) send(t *testing.T, repeat bool) {
	t.Helper()
	path := "/api/v1/verification/email-codes"
	input := map[string]string{"email": r.recipient(), "purpose": "general"}
	token := "fixture-" + r.name
	if r.accountUID != 0 {
		path = "/api/v1/me/2fa/email-codes"
		delete(input, "email")
		if !repeat {
			_, err := r.site.db.Collection("user-auths").InsertOne(t.Context(), bson.M{
				"UUID": r.name, "uid": r.accountUID, "email": r.recipient(), "emailLowerCase": r.recipient(),
				"roles": []string{"user"}, "authenticatorType": "email",
			})
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now().UTC()
			expiry := now.Add(time.Hour)
			_, err = r.site.db.Collection("user_sessions").InsertOne(t.Context(), bson.M{
				"sessionId": "session-" + r.name, "accountId": r.name, "uid": r.accountUID,
				"tokenHash": fmt.Sprintf("%x", sha256.Sum256([]byte(token))),
				"createdAt": now.UnixMilli(), "lastSeenAt": now.UnixMilli(),
				"expiresAt": expiry.UnixMilli(), "expiresAtDate": expiry,
			})
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	data, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, r.site.server.URL+path, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if r.header != "" || r.explicitEmpty {
		req.Header.Set("Accept-Language", r.header)
	}
	if r.accountUID != 0 {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := r.site.server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var got map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if repeat {
		failure, _ := got["error"].(map[string]any)
		message, _ := failure["message"].(string)
		id, _ := failure["requestId"].(string)
		if resp.StatusCode != http.StatusTooManyRequests || len(got) != 1 || len(failure) != 3 || failure["code"] != "verification.cooldown_active" || message == "" || id == "" || resp.Header.Get("Retry-After") != "55" {
			t.Fatalf("%s cooldown: http=%d retry=%q body=%v", r.name, resp.StatusCode, resp.Header.Get("Retry-After"), got)
		}
		return
	}
	expected := map[string]any{"sent": true}
	if r.newDuration == "" {
		expected["expiresInSeconds"] = float64(1800)
	}
	if resp.StatusCode != http.StatusOK || !reflect.DeepEqual(got, map[string]any{"data": expected}) {
		t.Fatalf("%s delivery: http=%d body=%v", r.name, resp.StatusCode, got)
	}
}

type goldenMail struct{ Subject, Text, HTML string }

//go:embed verification-mail.golden.json
var frozenMail []byte

func (r request) check(t *testing.T, got mailreceipt.Message, golden map[string]map[string]goldenMail) {
	t.Helper()
	collection, key, owner, scenario := "general-email-verification-codes", "emailLowerCase", r.recipient(), "SendGeneralEmailVerificationCode"
	if r.accountUID != 0 {
		collection, key, owner, scenario = "general-2fa-email-verification-codes", "uuid", r.name, "SendGeneral2FAEmailVerificationCode"
	}
	var stored struct {
		Code  string `bson:"verificationCode"`
		Sends int    `bson:"totalCreateTimesToday"`
	}
	if err := r.site.db.Collection(collection).FindOne(t.Context(), bson.M{key: owner}).Decode(&stored); err != nil || len(stored.Code) != 6 || stored.Sends != 1 {
		t.Fatal("mail delivery did not match one persisted reservation", err)
	}
	want := golden[r.locale][scenario]
	html := strings.ReplaceAll(want.HTML, "001239", stored.Code)
	text := strings.ReplaceAll(want.Text, "001239", stored.Code)
	if r.newDuration != "" {
		if strings.Count(html, r.oldDuration) != 1 || strings.Count(text, r.oldDuration) != 1 {
			t.Fatal("expected expiry phrase missing from independent golden")
		}
		html = strings.Replace(html, r.oldDuration, r.newDuration, 1)
		text = strings.Replace(text, r.oldDuration, r.newDuration, 1)
	}
	if got.Recipient != r.recipient() || got.Subject != want.Subject || got.HTML != html || got.Text != text {
		t.Fatal("wrong recipient, language, committed code or expiry copy", r.name)
	}
}

func TestMailLocaleAcrossInstancesAndVersionRollback(t *testing.T) {
	var golden map[string]map[string]goldenMail
	if err := json.Unmarshal(frozenMail, &golden); err != nil {
		t.Fatal(err)
	}
	_, aDB := mongotest.MongoDatabase(t, 0)
	_, bDB := mongotest.MongoDatabase(t, 0)
	settings := map[string]string{"GENERAL_EMAIL_VERIFICATION_CODE_TIMEOUT_MILLISECONDS": "75", "GENERAL_2FA_EMAIL_VERIFICATION_CODE_TIMEOUT_MILLISECONDS": "125"}
	a := site{fixtures.Start(t, "dev", aDB), aDB}
	current, closeCurrent := fixtures.Open(t, "dev", bDB, settings)
	stopCurrent := sync.OnceFunc(closeCurrent)
	t.Cleanup(stopCurrent)
	b := site{current, bDB}

	pair := func(label string, cases ...request) {
		t.Helper()
		t.Run(label, func(t *testing.T) {
			t.Run("concurrent", func(t *testing.T) {
				for _, tc := range cases {
					t.Run(tc.name, func(t *testing.T) {
						t.Parallel()
						tc.send(t, false)
					})
				}
			})
			if len(mailreceipt.Sent) != len(cases) {
				t.Fatal("each response must correspond to one completed delivery")
			}
			received := map[string]mailreceipt.Message{}
			for range cases {
				message := <-mailreceipt.Sent
				received[message.Recipient] = message
			}
			for _, tc := range cases {
				tc.send(t, true)
				tc.check(t, received[tc.recipient()], golden)
			}
			if len(mailreceipt.Sent) != 0 {
				t.Fatal("cooldown response repeated a delivery")
			}
		})
	}
	pair("two instances",
		request{site: a, name: "missing", locale: "en"},
		request{site: b, name: "factor-japanese", accountUID: 101, header: "ja-JP, en;q=0.5", locale: "ja", oldDuration: "30分", newDuration: "125ミリ秒"},
	)
	pair("both endpoints",
		request{site: a, name: "factor-indonesia", accountUID: 102, header: "id-ID", locale: "id"},
		request{site: b, name: "ordinary-english", header: "ii", locale: "en", oldDuration: "30 minutes", newDuration: "75 milliseconds"},
	)
	pair("one instance concurrent aliases",
		request{site: a, name: "wrong-case", header: "EN-us", locale: "en"},
		request{site: a, name: "chinese-alias", header: "zh-CN", locale: "zh-Hans"},
	)
	stopCurrent()
	restored := site{fixtures.Start(t, "dev", bDB), bDB}
	previous := request{site: restored, name: "ordinary-english", header: "ii"}
	previous.send(t, true)
	if len(mailreceipt.Sent) != 0 {
		t.Fatal("restoring default expiration redelivered an existing reservation")
	}
	pair("restore default expiration",
		request{site: restored, name: "restored-english", header: "en-US", locale: "en"},
		request{site: restored, name: "explicit-empty", accountUID: 103, explicitEmpty: true, locale: "en"},
	)
}
