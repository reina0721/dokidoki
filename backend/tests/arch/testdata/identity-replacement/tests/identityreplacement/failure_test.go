package identityreplacement_test

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"golang.org/x/crypto/argon2"
)

func TestUnknownProofFailuresOverHTTP(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	socket, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := socket.Addr().String()
	if err := socket.Close(); err != nil {
		t.Fatal(err)
	}
	site := fixtures.StartWithConfig(t, "dev", db, map[string]string{"TELEMETRY_METRICS_LISTEN": address})
	salt := []byte("external-fixture")
	key := argon2.IDKey([]byte("digest"), salt, 1, 8192, 1, 32)
	hash := "$argon2id$v=19$m=8192,t=1,p=1$" + base64.RawStdEncoding.EncodeToString(salt) + "$" + base64.RawStdEncoding.EncodeToString(key)
	const email = "proof@example.test"
	accounts := db.Collection("user-auths")
	if _, err = accounts.InsertOne(ctx, bson.M{"UUID": "reader", "uid": int64(24), "email": email, "emailLowerCase": email, "passwordHashHash": hash, "token": "original", "userDataBootstrapHint": "hint", "authenticatorType": "email"}); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		path, input, factor, code, message string
		status                             int
	}{
		{"/api/v1/auth/login", `{"email":"proof@example.test","password":"digest","verificationCode":"123456"}`, "email", "accounts.email_code_invalid", "The email verification code is invalid or malformed.", 401},
		{"/api/v1/auth/login", `{"email":"proof@example.test","password":"digest","totpCode":"123456"}`, "totp", "accounts.totp_invalid", "The TOTP verification code is invalid.", 401},
		{"/api/v1/auth/password-reset", `{"email":"proof@example.test","newPassword":"changed","verificationCode":"123456"}`, "", "accounts.verification_failed", "The verification code is invalid or has expired.", 422},
	} {
		if tc.factor != "" {
			if _, err := accounts.UpdateOne(ctx, bson.M{"UUID": "reader"}, bson.M{"$set": bson.M{"authenticatorType": tc.factor}}); err != nil {
				t.Fatal(err)
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, site.URL+tc.path, strings.NewReader(tc.input))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept-Language", "en")
		res, err := site.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var envelope struct {
			Error struct{ Code, Message, RequestID string }
		}
		dec := json.NewDecoder(res.Body)
		dec.DisallowUnknownFields()
		err = dec.Decode(&envelope)
		res.Body.Close()
		if err != nil || res.StatusCode != tc.status || len(res.Cookies()) != 0 || envelope.Error.Code != tc.code || envelope.Error.Message != tc.message {
			t.Fatalf("replacement proof response %s %s HTTP %d code %q cookies %d decode=%v", tc.path, tc.factor, res.StatusCode, envelope.Error.Code, len(res.Cookies()), err)
		}
	}
	if n, err := accounts.CountDocuments(ctx, bson.M{"UUID": "reader", "token": "original", "userDataBootstrapHint": "hint", "passwordHashHash": hash}); err != nil || n != 1 {
		t.Fatal("failed proof changed credentials", err)
	}
	res, err := site.Client().Get("http://" + address + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	content, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != 200 || !strings.Contains(string(content), `dokidoki_observations_total{operation="POST",outcome="client_error",signal="http.server"} 3`+"\n") || strings.Contains(string(content), "private-proof-provider-fixture") {
		t.Fatal("replacement failures were not recorded once each with a safe category")
	}
}
