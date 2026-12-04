// The test process owns a fresh replica. Only its private parent pipe receives
// credentials and independently read registration/session facts.
package witness_test

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"os"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/editions/testdata/communityfacts"
	"github.com/reina0721/dokidoki/backend/tests/editions/testdata/libraryfacts"
	"github.com/reina0721/dokidoki/backend/tests/editions/testdata/videofacts"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type fact struct{ Object, Outcome string }
type observation struct {
	Video                              videofacts.State
	Library                            libraryfacts.State
	Community                          communityfacts.State
	Facts                              []fact
	UID, Counter, ClaimUID, Issuer     int64
	UUID, Token, Hint, Code, ClaimUUID string
	Used                               bool
	Accounts, Profiles, Settings       int64
	Receipts                           []map[string]any
}

func TestIdentityWitness(t *testing.T) {
	replica := mongotest.StartAuthReplica(t)
	ctx := t.Context()
	const name = "identity_test"
	db := replica.Admin.Database(name)
	cmd := func(d bson.D) {
		t.Helper()
		if err := db.RunCommand(ctx, d).Err(); err != nil {
			t.Fatal(err)
		}
	}
	env := func(user string, roles bson.A) []string {
		t.Helper()
		pw := rand.Text()
		cmd(bson.D{{Key: "createUser", Value: user}, {Key: "pwd", Value: pw}, {Key: "roles", Value: roles}})
		return []string{"MONGODB_NAME=" + name, "MONGODB_URI=" + replica.CredentialURI(name, user, pw)}
	}
	const receipts = "verification-delivery-statements"
	for _, rule := range []struct {
		name    string
		actions bson.A
	}{{"mail_read", bson.A{"find"}}, {"mail_confirm", bson.A{"find", "update"}}} {
		cmd(bson.D{{Key: "createRole", Value: rule.name}, {Key: "privileges", Value: bson.A{bson.M{"resource": bson.M{"db": name, "collection": receipts}, "actions": rule.actions}}}, {Key: "roles", Value: bson.A{}}})
	}
	audit := replica.AuditAccess(t, name, "identity_audit")
	enc := json.NewEncoder(os.Stdout)
	if err := enc.Encode(map[string]any{"Writer": []string{"MONGODB_URI=" + audit.WriterURI, "MONGODB_NAME=" + name}, "Audit": []string{"AUDIT_DATABASE=identity_audit", "AUDIT_READER_USER=" + audit.ReaderUser, "AUDIT_READER_ROLE=" + audit.ReaderRole}, "VideoReader": env("video_reader", bson.A{"read"}), "Reader": env("reader", bson.A{"mail_read"}), "Confirm": env("confirmer", bson.A{"mail_confirm"})}); err != nil {
		t.Fatal(err)
	}
	insert := func(c string, d bson.M) {
		t.Helper()
		if _, err := db.Collection(c).InsertOne(ctx, d); err != nil {
			t.Fatal(err)
		}
	}
	dec := json.NewDecoder(os.Stdin)
	for {
		var a struct {
			Video                 *videofacts.Request
			Library               *libraryfacts.Request
			Community             *communityfacts.Request
			Action, Email, Invite string
			Paths                 []string
		}
		if err := dec.Decode(&a); errors.Is(err, io.EOF) {
			return
		} else if err != nil {
			t.Fatal(err)
		}
		if a.Video != nil {
			if err := enc.Encode(observation{Video: videoMongo(t, db, *a.Video)}); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if a.Library != nil {
			if err := enc.Encode(observation{Library: libraryMongo(t, db, *a.Library)}); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if a.Community != nil {
			if err := enc.Encode(observation{Community: communityMongo(t, db, *a.Community)}); err != nil {
				t.Fatal(err)
			}
			continue
		}
		var s observation
		switch a.Action {
		case "supersede":
			if _, err := db.Collection("general-email-verification-codes").UpdateOne(ctx, bson.M{"emailLowerCase": a.Email}, bson.M{"$set": bson.M{"verificationCode": "updated-generation"}}); err != nil {
				t.Fatal(err)
			}
		case "age-issuer":
			if _, err := db.Collection("user-auths").UpdateOne(ctx, bson.M{"UUID": a.Email}, bson.M{"$set": bson.M{"userCreateDateTime": int64(1)}}); err != nil {
				t.Fatal(err)
			}
		case "invite":
			insert("user-invitation-codes", bson.M{"invitationCode": a.Invite, "creatorUid": int64(0), "disabled": false})
		case "block-profile":
			cmd(bson.D{{Key: "collMod", Value: "user-infos"}, {Key: "validator", Value: bson.M{"uid": bson.M{"$lt": 0}}}})
		case "allow-profile":
			cmd(bson.D{{Key: "collMod", Value: "user-infos"}, {Key: "validator", Value: bson.M{}}})
		case "operator":
			insert("rbac-roles", bson.M{"roleName": "edition-operator", "roleUuid": "seed-admin", "apiPathPermissions": a.Paths})
			res, err := db.Collection("user-auths").UpdateOne(ctx, bson.M{"emailLowerCase": a.Email}, bson.M{"$set": bson.M{"roles": bson.A{"edition-operator"}}})
			if err != nil || res.MatchedCount != 1 {
				t.Fatal("operator membership", err)
			}
		case "audit":
			action := a.Email
			if action == "" {
				action = "accounts.register"
			}
			rows, err := audit.Reader.Database("identity_audit").Collection("audit-facts").Find(ctx, bson.M{"action": action})
			if err != nil {
				t.Fatal(err)
			}
			if err := rows.All(ctx, &s.Facts); err != nil {
				t.Fatal(err)
			}
		case "read":
			read := func(c string, q bson.M, v any) {
				t.Helper()
				err := db.Collection(c).FindOne(ctx, q).Decode(v)
				if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
					t.Fatal(err)
				}
			}
			var acct struct {
				UUID  string `bson:"UUID"`
				UID   int64  `bson:"uid"`
				Token string `bson:"token"`
				Hint  string `bson:"userDataBootstrapHint"`
			}
			read("user-auths", bson.M{"emailLowerCase": a.Email}, &acct)
			s.UID, s.UUID, s.Token, s.Hint = acct.UID, acct.UUID, acct.Token, acct.Hint
			var counter struct {
				Value int64 `bson:"sequenceValue"`
			}
			read("sequence-values", bson.M{"_id": "user"}, &counter)
			s.Counter = counter.Value
			for coll, n := range map[string]*int64{"user-auths": &s.Accounts, "user-infos": &s.Profiles, "user-settings": &s.Settings} {
				count, err := db.Collection(coll).CountDocuments(ctx, bson.M{})
				if err != nil {
					t.Fatal(err)
				}
				*n = count
			}
			var challenge struct {
				Code string `bson:"verificationCode"`
				Used bool   `bson:"used"`
			}
			read("general-email-verification-codes", bson.M{"emailLowerCase": a.Email}, &challenge)
			s.Code, s.Used = challenge.Code, challenge.Used
			var claim struct {
				Issuer int64  `bson:"creatorUid"`
				UID    int64  `bson:"assignee"`
				UUID   string `bson:"assigneeUUID"`
			}
			read("user-invitation-codes", bson.M{"invitationCode": a.Invite}, &claim)
			s.ClaimUID, s.ClaimUUID, s.Issuer = claim.UID, claim.UUID, claim.Issuer
			rows, err := db.Collection(receipts).Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{Key: "reservedAt", Value: 1}, {Key: "_id", Value: 1}}))
			if err != nil {
				t.Fatal(err)
			}
			for rows.Next(ctx) {
				var row struct {
					ID                   bson.ObjectID `bson:"_id"`
					Outcome, Restoration string
					Revision             int64
					Open                 bool
				}
				if err := rows.Decode(&row); err != nil {
					t.Fatal(err)
				}
				s.Receipts = append(s.Receipts, map[string]any{"ID": row.ID.Hex(), "Outcome": row.Outcome, "Restoration": row.Restoration, "Revision": row.Revision, "Open": row.Open})
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
			rows.Close(ctx)
		default:
			t.Fatal("unknown fixture operation")
		}
		if err := enc.Encode(s); err != nil {
			t.Fatal(err)
		}
	}
}
