package compat_test

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func isDeniedReceiptRead(err error) bool {
	var server mongo.ServerError
	return errors.As(err, &server) && server.HasErrorCode(13)
}

func TestMailDeliveryReviewCommandHasOnlyReceiptAccess(t *testing.T) {
	work := mongotest.PrivateDir(t)
	bin := buildCommand(t, work, "mail-delivery-ops")
	replica := mongotest.StartAuthReplica(t)
	db := replica.Admin.Database("delivery_review")
	const collection = "verification-delivery-statements"
	sentinel := rand.Text()
	secretRead, secretAck := rand.Text(), rand.Text()
	type user struct {
		name, key string
		actions   bson.A
	}
	for _, account := range []user{{"inspect", secretRead, bson.A{"find"}}, {"confirm", secretAck, bson.A{"find", "update"}}} {
		resource := bson.M{"db": db.Name(), "collection": collection}
		if db.RunCommand(t.Context(), bson.D{{Key: "createRole", Value: account.name}, {Key: "privileges", Value: bson.A{bson.M{"resource": resource, "actions": account.actions}}}, {Key: "roles", Value: bson.A{}}}).Err() != nil ||
			db.RunCommand(t.Context(), bson.D{{Key: "createUser", Value: account.name}, {Key: "pwd", Value: account.key}, {Key: "roles", Value: bson.A{account.name}}}).Err() != nil {
			t.Fatal("create minimal receipt review principal")
		}
		client := replica.Client(t, db.Name(), account.name, account.key)
		if err := client.Database(db.Name()).Collection("general-email-verification-codes").FindOne(t.Context(), bson.M{}).Err(); !isDeniedReceiptRead(err) {
			t.Fatal("receipt principal could read challenge data")
		}
	}
	at := time.Date(2023, 1, 2, 3, 4, 5, 678000000, time.UTC)
	before := at.Add(time.Minute).Format(time.RFC3339Nano)
	rows := db.Collection(collection)
	for i := range 35 {
		timestamp := at
		if i == 34 {
			timestamp = at.Add(time.Hour)
		}
		id, err := bson.ObjectIDFromHex(fmt.Sprintf("%024x", i+1))
		if err != nil {
			t.Fatal(err)
		}
		row := bson.M{"_id": id, "kind": "general", "reservedAt": timestamp, "outcome": "reserved", "restoration": "pending", "open": true, "revision": int64(1), "privateFixtureOnly": sentinel}
		if _, err := rows.InsertOne(t.Context(), row); err != nil {
			t.Fatal("seed receipt")
		}
	}
	challenges := db.Collection("general-email-verification-codes")
	if _, err := challenges.InsertOne(t.Context(), bson.M{"_id": "unchanged", "verificationCode": sentinel}); err != nil {
		t.Fatal("seed challenge")
	}
	original, err := challenges.FindOne(t.Context(), bson.M{"_id": "unchanged"}).Raw()
	if err != nil {
		t.Fatal("read original challenge")
	}
	type receipt struct {
		ID       string
		Revision int64
	}
	type result struct {
		Items        []receipt
		NextAfter    string
		Acknowledged *bool
		Failure      string
	}
	call := func(scenario, account, key, action, id string, revision int, wantOK bool) result {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), bin)
		cmd.Dir = work
		cmd.Env = append(testcheckout.RuntimeEnv(), "MONGODB_URI="+replica.CredentialURI(db.Name(), account, key), "MONGODB_NAME="+db.Name(), "VERIFICATION_DELIVERY_ACTION="+action, "VERIFICATION_DELIVERY_BEFORE="+before)
		if id != "" {
			cmd.Env = append(cmd.Env, "VERIFICATION_DELIVERY_ID="+id)
		}
		if revision != 0 {
			cmd.Env = append(cmd.Env, "VERIFICATION_DELIVERY_REVISION="+strconv.Itoa(revision))
		}
		var capture processReport
		capture.attach(cmd)
		err := cmd.Run()
		capture.check(t, "mail-"+scenario, err, sentinel, secretRead, secretAck, "mongodb://", "verificationCode", "privateFixtureOnly")
		var r result
		if (err == nil) != wantOK || (capture.stdout.Len() > 0 && json.Unmarshal(capture.stdout.Bytes(), &r) != nil) {
			t.Fatalf("unexpected result: %s success=%t", action, err == nil)
		}
		return r
	}
	call("invalid-action", "inspect", secretRead, "invalid-private-input", "", 0, false)
	first := call("list", "inspect", secretRead, "list", "", 0, true)
	if len(first.Items) != 32 || first.NextAfter != first.Items[31].ID {
		t.Fatal("first page")
	}
	tail := call("tail", "inspect", secretRead, "list", first.NextAfter, 0, true)
	if len(tail.Items) != 2 || tail.NextAfter != "" {
		t.Fatal("last page or cutoff")
	}
	item := first.Items[0]
	if r := call("denied", "inspect", secretRead, "acknowledge", item.ID, int(item.Revision), false); r.Failure != "operation_failed" {
		t.Fatal("read principal acknowledged a receipt")
	}
	if r := call("stale", "confirm", secretAck, "acknowledge", item.ID, int(item.Revision+1), false); r.Failure != "changed_or_closed" {
		t.Fatal("stale observation accepted")
	}
	if r := call("acknowledged", "confirm", secretAck, "acknowledge", item.ID, int(item.Revision), true); r.Acknowledged == nil || !*r.Acknowledged {
		t.Fatal("owner did not record review")
	}
	if r := call("duplicate", "confirm", secretAck, "acknowledge", item.ID, int(item.Revision), false); r.Failure != "changed_or_closed" {
		t.Fatal("duplicate review accepted")
	}
	call("empty", "inspect", secretRead, "list", tail.Items[1].ID, 0, true)
	var reviewed struct {
		Open                       bool
		Revision, ReviewedRevision int64
		ReviewedAt                 time.Time
		Outcome, Restoration       string
	}
	oid, err := bson.ObjectIDFromHex(item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := rows.FindOne(t.Context(), bson.M{"_id": oid}).Decode(&reviewed); err != nil || reviewed.Open || reviewed.Revision != 2 || reviewed.ReviewedRevision != 1 || reviewed.ReviewedAt.IsZero() || reviewed.Outcome != "reserved" || reviewed.Restoration != "pending" {
		t.Fatal("receipt decision did not preserve history at its reviewed revision")
	}
	current, err := challenges.FindOne(t.Context(), bson.M{"_id": "unchanged"}).Raw()
	if err != nil || !bytes.Equal(original, current) {
		t.Fatal("delivery operator changed the underlying challenge")
	}
}
