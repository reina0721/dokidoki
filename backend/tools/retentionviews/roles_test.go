//go:build mongodb

package retentionviews_test

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"flag"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/catalog/ops"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

//go:embed views.json
var plans []byte

var binary = flag.String("retention-cli", "", "optional real dokidoki-ops binary")

const private = "synthetic-private-retention-marker"

func TestMaintenanceChild(t *testing.T) {
	if os.Getenv("RETENTION_CHILD") != "1" {
		return
	}
	if ops.RunWithOverrides(context.Background(), map[string]string{"OPS_TARGET": "maintenance"}, os.Stderr) != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

type result struct {
	Mode      string
	Failure   string
	Retention []struct {
		Owner, View, Class string
		Count              int64
	}
	AsOf time.Time
}

func command(t *testing.T, uri, owner string, want int) result {
	t.Helper()
	exe := *binary
	var args []string
	if exe == "" {
		exe, _ = os.Executable()
		args = []string{"-test.run=^TestMaintenanceChild$"}
	} else {
		args = []string{"maintenance", "--mode", "retention"}
		if owner != "" {
			args = append(args, "--report", owner)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	dir := t.TempDir()
	cmd.Dir = dir
	cmd.Env = append(testcheckout.RuntimeEnv(), "RETENTION_CHILD=1", "DATA_DIR="+dir, "DATABASE_NAME=governance", "DATABASE_URI="+uri, "MAINTENANCE_MODE=retention", "MAINTENANCE_REPORT="+owner, "GENERAL_EMAIL_VERIFICATION_CODE_TIMEOUT_MILLISECONDS=60000", "GENERAL_2FA_EMAIL_VERIFICATION_CODE_TIMEOUT_MILLISECONDS=86400000")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatal("could not run isolated report")
		}
		code = ee.ExitCode()
	}
	if bytes.Contains(stdout.Bytes(), []byte(private)) || bytes.Contains(stderr.Bytes(), []byte(private)) || bytes.Contains(stderr.Bytes(), []byte(uri)) {
		t.Fatal("report disclosed fixture material")
	}
	var r result
	if code != want || json.Unmarshal(stdout.Bytes(), &r) != nil || r.Mode != "retention" || r.AsOf.IsZero() {
		t.Fatalf("unexpected command result: code %d expected %d, stdout bytes %d", code, want, stdout.Len())
	}
	if want != 0 && (r.Failure != "database_or_definition" || r.Retention != nil) {
		t.Fatal("unauthorized operation returned partial data")
	}
	return r
}

func checked(t *testing.T, err error, operation string) {
	t.Helper()
	if err != nil {
		t.Fatal(operation)
	}
}

func install(t *testing.T, db *mongo.Database) []string {
	t.Helper()
	var commands []json.RawMessage
	checked(t, json.Unmarshal(plans, &commands), "parse reviewed definitions")
	var names []string
	for _, raw := range commands {
		var ddl bson.D
		checked(t, bson.UnmarshalExtJSON(raw, false, &ddl), "decode reviewed view")
		checked(t, db.RunCommand(t.Context(), ddl).Err(), "DBA could not install redacted view")
		names = append(names, ddl[0].Value.(string))
	}
	return names
}

func TestScopedReportAndReaderRotation(t *testing.T) {
	rs := mongotest.StartAuthReplica(t)
	db := rs.Admin.Database("governance")
	ctx := t.Context()
	now := time.Now()
	recent := now.Add(-2 * time.Hour).UnixMilli()
	old := now.Add(-72 * time.Hour).UnixMilli()
	issued := now.UnixMilli()
	for _, name := range []string{"general-email-verification-codes", "general-2fa-email-verification-codes"} {
		_, err := db.Collection(name).InsertMany(ctx, []any{
			bson.M{"used": true, "verificationCode": private, "verificationCreatedDate": old, "totalCreateTimesToday": 8},
			bson.M{"used": false, "verificationCode": private, "verificationCreatedDate": recent, "lastVerifierAttemptDate": issued, "totalVerifierTimesToday": 2},
			bson.M{"used": false, "verificationCode": private, "verificationCreatedDate": old + 1, "totalVerifierTimesToday": 2},
			bson.M{"used": false, "verificationCreatedDate": private, "lastVerifierAttemptDate": private, "legacyPrivate": private},
		})
		checked(t, err, "seed old challenge BSON")
	}
	data := map[string][]any{
		"user-auths":               {bson.M{"token": private, "passwordHashHash": private, "userDataBootstrapHint": private, "passwordHint": private, "authenticatorType": "totp"}},
		"user-totp-authenticators": {bson.M{"enabled": true, "secret": private, "otpAuth": private, "backupCodeHash": bson.A{private}, "recoveryCodeHash": private}, bson.M{"enabled": false, "secret": private, "otpAuth": private}},
		"removed-videos":           {bson.M{"videoId": int64(88), "title": private, "_operatorUUID_": private, "_operatorUid_": int64(9), "editDateTime": issued}},
		"removed-video-comments":   {bson.M{"videoId": float64(4), "commentIndex": int32(11), "commentRoute": private, "text": private, "_operatorUUID_": private}},
	}
	for name, rows := range data {
		_, err := db.Collection(name).InsertMany(ctx, rows)
		checked(t, err, "seed restricted owner rows")
	}
	names := install(t, db)
	createRole := func(name string, collections []string) {
		t.Helper()
		grants := bson.A{}
		for _, col := range collections {
			grants = append(grants, bson.M{"resource": bson.M{"db": "governance", "collection": col}, "actions": bson.A{"find"}})
		}
		err := db.RunCommand(ctx, bson.D{{Key: "createRole", Value: name}, {Key: "privileges", Value: grants}, {Key: "roles", Value: bson.A{}}}).Err()
		checked(t, err, "install scoped read-only role")
	}
	verificationCols := []string{
		"general-email-verification-codes",
		"general-2fa-email-verification-codes",
		"user-totp-authenticators",
	}
	allRetentionCols := []string{
		"user-auths",
		"general-email-verification-codes",
		"general-2fa-email-verification-codes",
		"user-totp-authenticators",
		"removed-videos",
		"removed-video-comments",
	}
	createRole("all-views", names)
	createRole("all-retention", allRetentionCols)
	createRole("verification-reader", verificationCols)
	principal := func(user, role string) (string, *mongo.Database) {
		t.Helper()
		password := rand.Text()
		checked(t, db.RunCommand(ctx, bson.D{{Key: "createUser", Value: user}, {Key: "pwd", Value: password}, {Key: "roles", Value: bson.A{role}}}).Err(), "create isolated reader")
		return rs.CredentialURI("governance", user, password), rs.Client(t, "governance", user, password).Database("governance")
	}
	before, limited := principal("previous-retention-reader", "verification-reader")
	after, next := principal("replacement-retention-reader", "verification-reader")
	full, _ := principal("report-auditor", "all-retention")
	_, viewReader := principal("view-auditor", "all-views")
	first := command(t, before, "verification", 0)
	second := command(t, after, "verification", 0)
	if len(first.Retention) != len(second.Retention) {
		t.Fatal("rotation changed visible classes")
	}
	get := func(r result, view, class string) int64 {
		t.Helper()
		for _, row := range r.Retention {
			if row.View == view && row.Class == class {
				return row.Count
			}
		}
		t.Fatal("missing fixed class", class)
		return 0
	}
	for name, expected := range map[string]map[string]int64{
		"retention-verification-general": {"records": 4, "expiredWithCode": 2, "usedWithCode": 1, "unusedInsideTTL": 0, "unclassified": 1, "attemptUsesIssueTime": 2, "attemptQuotaToday": 1},
		"retention-verification-factor":  {"records": 4, "expiredWithCode": 1, "usedWithCode": 1, "unusedInsideTTL": 1, "unclassified": 1, "attemptUsesIssueTime": 2, "attemptQuotaToday": 1},
		"retention-verification-totp":    {"records": 2, "enabled": 1, "pending": 1, "secretPresent": 2, "backupMaterialPresent": 1},
	} {
		for class, n := range expected {
			if get(first, name, class) != n {
				t.Fatal("wrong owner/TTL/count", name, class)
			}
		}
	}
	report := command(t, full, "", 0)
	if get(report, "retention-accounts-auth", "tokenPresent") != 1 || get(report, "retention-videos-archive", "operatorPresent") != 1 || get(report, "retention-comments-archive", "numericFloor") != 1 {
		t.Fatal("lost retained credentials or archive facts")
	}
	for _, view := range names {
		cur, err := viewReader.Collection(view).Find(ctx, bson.M{})
		checked(t, err, "read sanitized view")
		for cur.Next(ctx) {
			if bytes.Contains(cur.Current, []byte(private)) || cur.Current.Lookup("_id").Type != 0 {
				t.Fatal("view gave operator a secret or document identity")
			}
		}
		checked(t, cur.Err(), "read view cursor")
		checked(t, cur.Close(ctx), "close view cursor")
	}
	for _, name := range allRetentionCols {
		if viewReader.Collection(name).FindOne(ctx, bson.M{}).Err() == nil {
			t.Fatal("view reader obtained original material")
		}
	}
	if _, err := next.Collection("general-email-verification-codes").DeleteOne(ctx, bson.M{}); err == nil {
		t.Fatal("reader cleared an owner record")
	}
	if _, err := next.Collection("general-email-verification-codes").UpdateOne(ctx, bson.M{}, bson.M{"$set": bson.M{"used": true}}); err == nil {
		t.Fatal("reader wrote data")
	}
	command(t, before, "accounts", 1)
	checked(t, db.RunCommand(ctx, bson.D{{Key: "revokeRolesFromUser", Value: "previous-retention-reader"}, {Key: "roles", Value: bson.A{"verification-reader"}}}).Err(), "revoke old identity")
	if limited.Collection(verificationCols[0]).FindOne(ctx, bson.M{}).Err() == nil {
		t.Fatal("old session retained access after revocation")
	}
	command(t, before, "verification", 1)
	command(t, after, "verification", 0)
	if n, err := db.Collection("general-email-verification-codes").CountDocuments(ctx, bson.M{"verificationCode": private}); err != nil || n != 3 {
		t.Fatal("report changed challenge data")
	}
}
