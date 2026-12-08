//go:build mongodb

package retentionviews_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
	"go.mongodb.org/mongo-driver/v2/bson"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestDataMaintenanceInspectionAndRetentionWire(t *testing.T) {
	rs := mongotest.StartAuthReplica(t)
	db := rs.Admin.Database("governance")
	ctx := t.Context()
	_ = install(t, db)
	for _, row := range []struct {
		coll string
		doc  bson.M
	}{
		{"user-auths", bson.M{"UUID": "same", "uid": int64(1), "email": "a@fixture.test", "token": "private-sentinel"}},
		{"user-auths", bson.M{"UUID": "same", "uid": "2", "token": "private-sentinel"}},
		{"video-tags", bson.M{"tagId": int32(7), "tagNameList": bson.A{bson.M{"tagName": bson.A{bson.M{"name": "portable"}}}}}},
		{"general-email-verification-codes", bson.M{"verificationCreatedDate": int64(1000), "used": false, "verificationCode": "private-sentinel"}},
	} {
		if _, err := db.Collection(row.coll).InsertOne(ctx, row.doc); err != nil {
			t.Fatal(err)
		}
	}
	retentionCols := []string{
		"user-auths",
		"general-email-verification-codes",
		"general-2fa-email-verification-codes",
		"user-totp-authenticators",
		"removed-videos",
		"removed-video-comments",
	}
	grants := bson.A{}
	for _, col := range retentionCols {
		grants = append(grants, bson.M{"resource": bson.M{"db": db.Name(), "collection": col}, "actions": bson.A{"find"}})
	}
	if err := db.RunCommand(ctx, bson.D{{Key: "createRole", Value: "retention-reader"}, {Key: "privileges", Value: grants}, {Key: "roles", Value: bson.A{}}}).Err(); err != nil {
		t.Fatal("could not install scoped retention role")
	}
	user := func(name, role string) string {
		t.Helper()
		key := rand.Text()
		if err := db.RunCommand(ctx, bson.D{{Key: "createUser", Value: name}, {Key: "pwd", Value: key}, {Key: "roles", Value: bson.A{role}}}).Err(); err != nil {
			t.Fatal("could not create role-bound fixture")
		}
		return rs.CredentialURI(db.Name(), name, key)
	}
	readonly, viewonly := user("inspector", "read"), user("reporter", "retention-reader")
	call := func(mode, owner, ttl, uri string) ([]byte, []byte, error) {
		t.Helper()
		exe := *binary
		var args []string
		if exe == "" {
			exe, _ = os.Executable()
			args = []string{"-test.run=^TestMaintenanceChild$"}
		}
		scope, stop := context.WithTimeout(ctx, 20*time.Second)
		defer stop()
		cmd := exec.CommandContext(scope, exe, args...)
		dir := t.TempDir()
		cmd.Dir = dir
		cmd.Env = append(testcheckout.RuntimeEnv(), "RETENTION_CHILD=1", "DATA_DIR="+dir, "DATABASE_NAME="+db.Name(), "DATABASE_URI="+uri, "MAINTENANCE_MODE="+mode, "MAINTENANCE_REPORT="+owner, "GENERAL_EMAIL_VERIFICATION_CODE_TIMEOUT_MILLISECONDS="+ttl)
		var out, log bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &log
		err := cmd.Run()
		if bytes.Contains(out.Bytes(), []byte("private-sentinel")) || bytes.Contains(log.Bytes(), []byte("private-sentinel")) || bytes.Contains(log.Bytes(), []byte(uri)) {
			t.Fatal("maintenance disclosed a value")
		}
		return out.Bytes(), log.Bytes(), err
	}
	for _, tc := range []struct{ owner, mode, digest string }{
		{"", "inspect", "bc7f8dd3b04de086f28ddb63ac4ccd3671a1833b01b0c40ddcc9126d66e6e8f0"},
		{"", "retention", "df372744f983b5f7bf20e1c32a98b28bbeead6de8a368326c81ed376a79c4ba1"},
		{"accounts", "retention", "0caccf07f28c63b02948ef5b215ae4cf34b8da5b88e02f2614061e41c14dc0aa"},
		{"comments", "retention", "0063022ba3a69d2b52f4a720ec2c5f285f50a220037b45de8b6e2677179741b1"},
		{"verification", "retention", "bad6e7608e3995cf282b13a753d2a419f7ea990ee8678eeb3ee8ffe43574f981"},
		{"videos", "retention", "64c445ce1324962790c1e68c5a84072c30785180ed25187487e441064452867b"},
	} {
		t.Run(tc.mode+"/"+tc.owner, func(t *testing.T) {
			uri := viewonly
			if tc.mode == "inspect" {
				uri = readonly
			}
			raw, _, err := call(tc.mode, tc.owner, "60000", uri)
			if err != nil {
				t.Fatal("native command failed", err)
			}
			var report struct {
				AsOf        string
				Inspections []struct{ ID string }
			}
			if json.Unmarshal(raw, &report) != nil || len(raw) == 0 || raw[len(raw)-1] != '\n' {
				t.Fatal("invalid command entity")
			}
			normalize := func(raw []byte) []byte {
				if tc.mode == "inspect" {
					return raw
				}
				var x struct{ AsOf string }
				if json.Unmarshal(raw, &x) != nil {
					t.Fatal("invalid report")
				}
				if _, err := time.Parse(time.RFC3339Nano, x.AsOf); err != nil {
					t.Fatal("invalid asOf")
				}
				return bytes.Replace(raw, []byte(`"asOf":"`+x.AsOf+`"`), []byte(`"asOf":"<observed>"`), 1)
			}
			if tc.mode == "inspect" {
				var ids []string
				for _, f := range report.Inspections {
					ids = append(ids, f.ID)
				}
				uniqueIDs := slices.Compact(slices.Clone(ids))
				if !slices.IsSorted(ids) || len(uniqueIDs) != 217 {
					t.Fatalf("expected 217 ordered check IDs, got sorted=%v count=%d", slices.IsSorted(ids), len(uniqueIDs))
				}
			}
			if tc.owner == "accounts" || tc.mode == "inspect" {
				unrelated, _, err := call(tc.mode, tc.owner, "invalid-unselected-ttl", uri)
				if err != nil || !bytes.Equal(normalize(unrelated), normalize(raw)) {
					t.Fatal("unselected TTL affected command")
				}
			}
			normalized := normalize(raw)
			digest := fmt.Sprintf("%x", sha256.Sum256(normalized))
			if digest != tc.digest {
				t.Errorf("length=%d sha256=%s", len(normalized), digest)
			}
		})
	}
	out, log, err := call("retention", "verification", "private-invalid-ttl", viewonly)
	if err == nil || len(out) != 0 || bytes.Contains(log, []byte("private-invalid-ttl")) {
		t.Fatal("invalid selected input reached report output")
	}
	if *binary != "" && !strings.Contains(string(log), "GENERAL_EMAIL_VERIFICATION_CODE_TIMEOUT_MILLISECONDS") {
		t.Fatalf("invalid TTL did not identify its field: %q", log)
	}
}
