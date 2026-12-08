package expressionlegacy_test

import (
	_ "embed"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/integrations/mailreceipt"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

//go:embed verification-mail.golden.json
var golden []byte

func TestFrozenDeliveryThroughRegisterMail(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	site := fixtures.Start(t, "dev", db)
	const recipient = "fixture@example.test"
	const payload = `{"email":"fixture@example.test","purpose":"login"}`
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, site.URL+"/api/v1/verification/email-codes", strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept-Language", "ii")
	response, err := site.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var body struct {
		Data struct {
			Sent             bool
			ExpiresInSeconds int
		}
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil || !body.Data.Sent || body.Data.ExpiresInSeconds != 1800 || response.StatusCode != http.StatusOK {
		t.Fatalf("mail request failed: http=%d err=%v", response.StatusCode, err)
	}
	var stored struct {
		Code string `bson:"verificationCode"`
	}
	if err := db.Collection("general-email-verification-codes").FindOne(ctx, bson.M{"emailLowerCase": recipient}).Decode(&stored); err != nil || len(stored.Code) != 6 {
		t.Fatal("no committed six-digit code", err)
	}
	var want struct{ Subject, Text, HTML string }
	if err := json.Unmarshal(golden, &want); err != nil {
		t.Fatal(err)
	}
	if len(mailreceipt.Sent) != 1 {
		t.Fatal("request did not deliver exactly once")
	}
	got := <-mailreceipt.Sent
	if got.Recipient != recipient || got.Subject != want.Subject || got.Text != strings.ReplaceAll(want.Text, "001239", stored.Code) || got.HTML != strings.ReplaceAll(want.HTML, "001239", stored.Code) {
		t.Fatal("sender changed the frozen subject, text, HTML or committed code")
	}
}
