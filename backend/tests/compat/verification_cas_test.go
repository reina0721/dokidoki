package compat_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"golang.org/x/crypto/bcrypt"
)

// Exercise the generated account.factor and verification.proof together against
// the same database. Two first-party requests compete for the same backup code.
func TestFullSiteTOTPRemovalIsSingleUse(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 35*time.Second)
	site := fixtures.Start(t, "dev", db)
	const uuid = "verification-cas-test"
	const credential = "fixture-password-digest"
	const backup = "A12345"
	hash, err := bcrypt.GenerateFromPassword([]byte(credential), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	backupHash, err := bcrypt.GenerateFromPassword([]byte(backup), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Collection("user-auths").InsertOne(ctx, bson.M{"UUID": uuid, "uid": int64(17), "token": "active", "email": "verification@example.test", "emailLowerCase": "verification@example.test", "passwordHashHash": string(hash), "authenticatorType": "totp"}); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Collection("user-totp-authenticators").InsertOne(ctx, bson.M{"UUID": uuid, "enabled": true, "secret": "JBSWY3DPEHPK3PXP", "otpAuth": "otpauth://totp/fixture", "backupCodeHash": bson.A{string(backupHash)}, "attempts": 0, "lastAttemptTime": int64(0)}); err != nil {
		t.Fatal(err)
	}
	url := site.URL + "/user/deleteTotpAuthenticatorByTotpVerificationCodeController"
	call := func(token string) (bool, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodDelete, url, strings.NewReader("{\"clientOtp\":\""+backup+"\",\"passwordHash\":\""+credential+"\"}"))
		if err != nil {
			return false, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "uuid", Value: uuid})
		req.AddCookie(&http.Cookie{Name: "token", Value: token})
		res, err := site.Client().Do(req)
		if err != nil {
			return false, err
		}
		defer res.Body.Close()
		var body bytes.Buffer
		if _, err = body.ReadFrom(res.Body); err != nil {
			return false, err
		}
		var v struct {
			Success bool
			Message string
		}
		err = json.Unmarshal(body.Bytes(), &v)
		if res.StatusCode != 200 || v.Message == "" {
			t.Errorf("status=%d message present=%v", res.StatusCode, v.Message != "")
		}
		return v.Success, err
	}
	if ok, err := call("rotated"); err != nil || ok {
		t.Fatalf("stale session succeeded=%v error=%v", ok, err)
	}
	var wg sync.WaitGroup
	outcomes := make(chan bool, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := call("active")
			if err != nil {
				t.Error(err)
			}
			outcomes <- ok
		}()
	}
	wg.Wait()
	close(outcomes)
	n := 0
	for ok := range outcomes {
		if ok {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("successful removals=%d", n)
	}
	if remaining, err := db.Collection("user-totp-authenticators").CountDocuments(ctx, bson.M{"UUID": uuid}); err != nil || remaining != 0 {
		t.Fatal("device cleanup", remaining, err)
	}
	if rows, err := db.Collection("user-auths").CountDocuments(ctx, bson.M{"UUID": uuid, "token": "active", "authenticatorType": "none"}); err != nil || rows != 1 {
		t.Fatal("account CAS", rows, err)
	}
}
