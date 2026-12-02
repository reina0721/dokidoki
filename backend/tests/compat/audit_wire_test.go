package compat_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type wireFact struct {
	ID          string    `bson:"_id"`
	Correlation string    `bson:"correlationId"`
	Action      string    `bson:"action"`
	Actor       string    `bson:"actor"`
	Object      string    `bson:"object"`
	Outcome     string    `bson:"outcome"`
	Occurred    time.Time `bson:"occurredAt"`
	Confirmed   time.Time `bson:"confirmedAt"`
	Expires     time.Time `bson:"expiresAt"`
}

type auditDecision struct{ action, outcome, actor, object string }

func TestServerfullHTTPSAuditFacts(t *testing.T) {
	rs := mongotest.StartAuthReplica(t)
	const business, ledger = "business_wire", "audit_wire"
	const uuid, token, forged, stale = "wire-verified-moderator", "wire-secret-token", "wire-forged-subject", "wire-stale-token"
	const group, role = "wire-private-group", "wire-private-role"
	const key, secret = "wire-private-access-key", "wire-private-access-secret"
	const callerID = "0123456789abcdef0123456789abcdef"
	const approve = "/feed/administratorApproveFeedGroupInfoChange"
	const remove = "/feed/administratorDeleteFeedGroup"
	const create = "/rbac/createRbacRole"
	const staging = "/secret/getStgEnvBackEndSecret"
	const historical = "{\"success\":false,\"message\":\"管理员通过动态分组信息更新审核成功\"}\n"
	access := rs.AuditAccess(t, business, ledger)
	db := access.Writer.Database(business)
	facts := access.Reader.Database(ledger).Collection("audit-facts")
	logs := captureLog(t)
	settings := map[string]string{
		"LOG_LEVEL":      "info",
		"AUDIT_DATABASE": ledger, "AUDIT_READER_USER": access.ReaderUser, "AUDIT_READER_ROLE": access.ReaderRole,
		"AUDIT_RETENTION_DAYS": "30", "AUDIT_JOURNAL_PATH": filepath.Join(mongotest.PrivateDir(t), "audit.db"),
		// An empty secret name fails inside the authorized read, before a remote request.
		"AWS_SECRET_REGION": "us-east-1", "AWS_SECRET_ACCESS_KEY": key, "AWS_SECRET_ACCESS_SECRET": secret,
	}
	operator, anonymous, certDER := fixtures.LogControlTLS(t, settings)
	site, stop := fixtures.OpenWithURI(t, "dev", db, access.WriterURI, settings)
	t.Cleanup(stop)
	for coll, doc := range map[string]bson.M{
		"user-auths":  {"UUID": uuid, "uid": int64(12), "token": token, "roles": bson.A{"moderation"}},
		"rbac-roles":  {"roleName": "moderation", "apiPathPermissions": bson.A{approve, remove, create, staging}},
		"feed-groups": {"feedGroupUuid": group, "feedGroupCreatorUuid": "author", "isUpdatedAfterReview": true},
	} {
		if _, err := db.Collection(coll).InsertOne(rs.Context, doc); err != nil {
			t.Fatalf("could not seed %s", coll)
		}
	}
	request := func(method, path, subject, credential, body, content string, status int) []byte {
		t.Helper()
		r, err := http.NewRequestWithContext(rs.Context, method, site.URL+path+"?private-query=wire-query-value", strings.NewReader(body))
		if err != nil {
			t.Fatal("could not create fixture request")
		}
		fixtures.SetSession(r, subject, credential)
		r.Header.Set("X-Request-ID", callerID)
		r.Header.Set("Content-Type", "application/json")
		resp, err := site.Client().Do(r)
		if err != nil {
			t.Fatal("protected HTTPS request failed")
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != status || resp.TLS == nil || resp.Header.Get("Content-Type") != content {
			t.Fatalf("%s %s: status %d or content type differs", method, path, resp.StatusCode)
		}
		return data
	}
	seen := map[string]bool{}
	correlations := map[string]bool{}
	allNew := func(want ...auditDecision) {
		t.Helper()
		c, err := facts.Find(rs.Context, bson.D{})
		if err != nil {
			t.Fatal("audit reader could not read confirmed facts")
		}
		defer c.Close(rs.Context)
		var decisions []auditDecision
		var correlation string
		for c.Next(rs.Context) {
			raw := c.Current
			var row wireFact
			if err := bson.Unmarshal(raw, &row); err != nil {
				t.Fatal("failed to decode a stored fact")
			}
			if seen[row.ID] {
				continue
			}
			for _, input := range []string{uuid, token, forged, stale, group, role, key, secret, callerID, "wire-query-value", "wire-spoofed-operator", string(certDER)} {
				if bytes.Contains(raw, []byte(input)) {
					t.Fatal("private input reached persisted BSON")
				}
			}
			fields, err := raw.Elements()
			if err != nil {
				t.Fatal("malformed fact")
			}
			for _, field := range fields {
				switch field.Key() {
				case "_id", "correlationId", "action", "outcome", "actor", "object", "occurredAt", "confirmedAt", "expiresAt":
				default:
					t.Fatal("unexpected field persisted")
				}
			}
			if !audit.HexID(row.ID) || !audit.HexID(row.Correlation) || correlations[row.Correlation] || (correlation != "" && correlation != row.Correlation) || row.Confirmed.Before(row.Occurred) || !row.Expires.Equal(row.Confirmed.AddDate(0, 0, 30)) {
				t.Fatal("invalid identifiers, retention, or fact linked to another request")
			}
			correlation = row.Correlation
			seen[row.ID] = true
			decisions = append(decisions, auditDecision{row.Action, row.Outcome, row.Actor, row.Object})
		}
		if c.Err() != nil || len(decisions) != len(want) {
			t.Fatalf("got %d new audit facts, want %d", len(decisions), len(want))
		}
		for _, expected := range want {
			if !slices.Contains(decisions, expected) {
				t.Fatalf("missing %s %s", expected.action, expected.outcome)
			}
		}
		correlations[correlation] = true
	}
	count := func(collection string, filter bson.M, want int64) {
		t.Helper()
		n, err := db.Collection(collection).CountDocuments(rs.Context, filter)
		if err != nil || n != want {
			t.Fatalf("unexpected %s mutation count", collection)
		}
	}
	const jsonType = "application/json; charset=utf-8"
	const groupBody = `{"feedGroupUuid":"` + group + `"}`
	actor := audit.UUID(uuid).String()
	target := audit.Ref("group", group).String()
	protectedRoute := audit.Ref("operation", "feed-groups\x00POST "+approve).String()

	b := request("POST", approve, forged, token, groupBody, "text/plain; charset=utf-8", 403)
	if string(b) != "用户 UUID: "+forged+" 在访问 "+approve+" 的权限不足，或者用户不存在" {
		t.Fatal("changed path denial wire")
	}
	allNew(auditDecision{"guard.path", "denied", "", protectedRoute})

	b = request("POST", approve, uuid, stale, groupBody, jsonType, 200)
	if string(b) != "{\"success\":false,\"message\":\"管理员通过动态分组信息更新审核失败，非法用户\"}\n" {
		t.Fatal("changed session denial wire")
	}
	allNew(auditDecision{"guard.session", "denied", "", protectedRoute})
	count("feed-groups", bson.M{"feedGroupUuid": group, "isUpdatedAfterReview": true}, 1)

	b = request("POST", approve, uuid, token, groupBody, jsonType, 200)
	if string(b) != historical {
		t.Fatal("changed approval wire")
	}
	allNew(auditDecision{"feedgroup.approve", "succeeded", actor, target})
	count("feed-groups", bson.M{"feedGroupUuid": group, "isUpdatedAfterReview": false}, 1)

	for _, outcome := range []string{"succeeded", "unchanged"} {
		b = request("DELETE", remove, uuid, token, groupBody, jsonType, 200)
		if string(b) != historical {
			t.Fatal("changed deletion wire")
		}
		allNew(auditDecision{"feedgroup.delete", outcome, actor, target})
		count("feed-groups", bson.M{"feedGroupUuid": group}, 0)
	}
	b = request("POST", create, uuid, token, `{"roleName":"`+role+`"}`, jsonType, 200)
	var result struct {
		Success bool
		Message string
		Result  struct{ RoleName, CreatorUUID string }
	}
	if json.Unmarshal(b, &result) != nil || !result.Success || result.Message != "创建 RBAC 角色成功" || result.Result.RoleName != role || result.Result.CreatorUUID != uuid {
		t.Fatal("changed role creation response")
	}
	allNew(auditDecision{"rbac.role.create", "succeeded", actor, audit.Ref("rbac-role", role).String()})
	count("rbac-roles", bson.M{"roleName": role, "creatorUuid": uuid}, 1)

	b = request("GET", staging, uuid, token, "", jsonType, 200)
	if string(b) != "{\"success\":false,\"message\":\"获取预生产环境后端环境变量机密失败，环境变量中未提供机密名\",\"result\":{}}\n" {
		t.Fatal("changed authorized secret failure response")
	}
	allNew(auditDecision{"stagingsecrets.read", "allowed", actor, ""}, auditDecision{"stagingsecrets.read", "failed", actor, ""})

	verifyLogControlLease(t, site, operator, anonymous, logs, facts)
	operatorID := audit.Ref("operator", string(certDER)).String()
	allNew(auditDecision{"telemetry.level.error", "allowed", operatorID, ""}, auditDecision{"telemetry.level.error", "succeeded", operatorID, ""}, auditDecision{"telemetry.level.expire", "succeeded", "", ""})

	requireAccessDenied(t, access.Reader.Database(business).Collection("user-auths").FindOne(rs.Context, bson.M{}).Err())
	_, err := facts.UpdateOne(rs.Context, bson.M{"_id": "unused"}, bson.M{"$set": bson.M{"outcome": "test"}})
	requireAccessDenied(t, err)
	_, err = access.Writer.Database(ledger).Collection("audit-facts").DeleteOne(rs.Context, bson.M{"_id": "unused"})
	requireAccessDenied(t, err)
	if len(correlations) != 8 || len(seen) != 11 {
		t.Fatal("unexpected number of confirmed facts or request identities")
	}
	t.Logf("confirmed %d audit facts across %d request correlations, 30-day retention, reader/writer restrictions and one-second mTLS lease with observed restoration", len(seen), len(correlations))
}

func requireAccessDenied(t *testing.T, err error) {
	t.Helper()
	var server mongo.ServerError
	if !errors.As(err, &server) || !server.HasErrorCode(13) {
		t.Fatal("MongoDB did not enforce the deployed role boundary")
	}
}
