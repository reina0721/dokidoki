// The parent exchanges fixture commands over private pipes. This native
// witness owns its replica and never accepts external Mongo credentials.
package witness_test

import (
	"bufio"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type fact struct {
	ID                             string `bson:"_id"`
	Correlation                    string `bson:"correlationId"`
	Action, Actor, Object, Outcome string
	Occurred                       time.Time `bson:"occurredAt"`
	Confirmed                      time.Time `bson:"confirmedAt"`
	Expires                        time.Time `bson:"expiresAt"`
}

func TestOwnedOperatorWitness(t *testing.T) {
	r := mongotest.StartAuthReplica(t)
	const business = "edition_work"
	const audit = "edition_audit"
	ctx := t.Context()
	db := r.Admin.Database(business)
	ledger := r.Admin.Database(audit)
	access := r.AuditAccess(t, business, audit)
	readKey := rand.Text()
	if err := db.RunCommand(ctx, bson.D{{Key: "createUser", Value: "inspector"}, {Key: "pwd", Value: readKey}, {Key: "roles", Value: bson.A{"read"}}}).Err(); err != nil {
		t.Fatal("create restricted operator")
	}
	enc := json.NewEncoder(os.Stdout)
	if err := enc.Encode(map[string]any{"Writer": []string{"MONGODB_URI=" + access.WriterURI, "MONGODB_NAME=" + business}, "Reader": []string{"MONGODB_URI=" + r.CredentialURI(business, "inspector", readKey), "MONGODB_NAME=" + business}, "Audit": []string{"AUDIT_DATABASE=" + audit, "AUDIT_READER_USER=" + access.ReaderUser, "AUDIT_READER_ROLE=" + access.ReaderRole}}); err != nil {
		t.Fatal("send fixture credentials")
	}
	scan := bufio.NewScanner(os.Stdin)
	for scan.Scan() {
		action := scan.Text()
		state := struct {
			Counter, Fence, Phase int64
			Owner, Status         string
			Facts                 []fact
		}{}
		var err error
		var allow = bson.M{}
		switch action {
		case "seed":
			_, err = db.Collection("maintenance-checkpoints").DeleteMany(ctx, bson.M{})
			if err == nil {
				var rows []any
				for n := 1; n <= 130; n++ {
					row := bson.M{"UUID": fmt.Sprintf("U%03d", n), "uid": int64(n), "token": fmt.Sprintf("fixture-secret-%d", n)}
					if n == 1 {
						row["userDataBootstrapHint"] = "fixture-hint"
						row["passwordHashHash"] = "fixture-digest"
						row["passwordHint"] = "fixture-password-hint"
						row["authenticatorType"] = "totp"
					}
					rows = append(rows, row)
				}
				_, err = db.Collection("user-auths").InsertMany(ctx, rows)
			}
			if err == nil {
				raw, e := os.ReadFile(os.Getenv("EDITION_VIEWS"))
				if e != nil {
					t.Fatal("read real views")
				}
				var defs []json.RawMessage
				if json.Unmarshal(raw, &defs) != nil {
					t.Fatal("invalid views")
				}
				for _, def := range defs {
					var d bson.D
					if bson.UnmarshalExtJSON(def, false, &d) != nil {
						t.Fatal("invalid view")
					}
					if d[0].Value == "retention-accounts-auth" {
						err = db.RunCommand(ctx, d).Err()
						break
					}
				}
			}
		case "invalid-account":
			_, err = db.Collection("user-auths").InsertOne(ctx, bson.M{"UUID": "invalid", "uid": int64(0), "token": "fixture-invalid"})
		case "replace-with-max":
			_, err = db.Collection("user-auths").UpdateOne(ctx, bson.M{"UUID": "invalid"}, bson.M{"$set": bson.M{"uid": int64(math.MaxInt64)}})
		case "block-checkpoint", "allow-checkpoint":
			if action == "block-checkpoint" {
				allow = bson.M{"status": bson.M{"$ne": "complete"}}
			}
			err = db.RunCommand(ctx, bson.D{{Key: "collMod", Value: "maintenance-checkpoints"}, {Key: "validator", Value: allow}}).Err()
		case "busy", "expire":
			until := time.Now().Add(time.Hour)
			if action == "expire" {
				until = time.Unix(1, 0)
			}
			_, err = db.Collection("maintenance-checkpoints").UpdateOne(ctx, bson.M{"_id": "accounts.uid", "status": "running"}, bson.M{"$set": bson.M{"leaseUntil": until}})
		case "state":
			var counter struct {
				Value int64 `bson:"sequenceValue"`
			}
			err = db.Collection("sequence-values").FindOne(ctx, bson.M{"_id": "user"}).Decode(&counter)
			if errors.Is(err, mongo.ErrNoDocuments) {
				err = nil
			}
			state.Counter = counter.Value
			if err == nil {
				var cp struct {
					Fence, Stage  int64
					Owner, Status string
				}
				err = db.Collection("maintenance-checkpoints").FindOne(ctx, bson.M{"_id": "accounts.uid"}).Decode(&cp)
				if errors.Is(err, mongo.ErrNoDocuments) {
					err = nil
				}
				state.Fence, state.Phase, state.Owner, state.Status = cp.Fence, cp.Stage, cp.Owner, cp.Status
			}
		case "block-facts", "allow-facts":
			if action == "block-facts" {
				allow = bson.M{"action": bson.M{"$ne": "telemetry.level.reset"}}
			}
			err = ledger.RunCommand(ctx, bson.D{{Key: "collMod", Value: "audit-facts"}, {Key: "validator", Value: allow}}).Err()
		case "facts":
			c := access.Reader.Database(audit).Collection("audit-facts")
			cur, e := c.Find(ctx, bson.M{"action": "telemetry.level.reset"})
			if e != nil {
				t.Fatal("reader cannot inspect facts")
			}
			err = cur.All(ctx, &state.Facts)
		case "reader-denied":
			_, e := access.Reader.Database(audit).Collection("audit-facts").DeleteOne(ctx, bson.M{"_id": "no-such-event"})
			var de mongo.ServerError
			if !errors.As(e, &de) || !de.HasErrorCode(13) {
				t.Fatal("reader can remove facts")
			}
		default:
			t.Fatal("invalid witness action")
		}
		if err != nil {
			t.Fatalf("native fixture %s: %T", action, err)
		}
		if err := enc.Encode(state); err != nil {
			t.Fatal("write witness state")
		}
	}
	if err := scan.Err(); err != nil {
		t.Fatal("read witness commands")
	}
}
