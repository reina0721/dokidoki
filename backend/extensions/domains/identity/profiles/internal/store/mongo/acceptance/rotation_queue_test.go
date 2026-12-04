package acceptance_test

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestQueuedHintRotationRechecksCurrentRoleAndSession(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	const path = "/user/adminRotationAllUserDataBootstrapHintController"
	users := db.Collection("user-auths")
	for i, uid := range []string{"active", "lose-role", "lose-session", "canceled"} {
		_, e := users.InsertOne(ctx, bson.M{"_id": i, "UUID": uid, "uid": i + 1, "email": uid + "@invalid.test", "emailLowerCase": uid + "@invalid.test", "token": "session-" + uid, "roles": bson.A{"staff"}, "userDataBootstrapHint": "original"})
		if e != nil {
			t.Fatal(e)
		}
	}
	if _, e := db.Collection("rbac-roles").InsertOne(ctx, bson.M{"roleName": "staff", "apiPathPermissions": bson.A{path}}); e != nil {
		t.Fatal(e)
	}
	socket, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	addr := socket.Addr().String()
	if e = socket.Close(); e != nil {
		t.Fatal(e)
	}
	server := fixtures.StartWithConfig(t, "dev", db, map[string]string{"TELEMETRY_METRICS_LISTEN": addr})
	otherCtx, otherDB := mongotest.MongoDatabase(t, 30*time.Second)
	if _, err := otherDB.Collection("user-auths").InsertOne(otherCtx, bson.M{"UUID": "independent", "uid": 1, "email": "one@invalid.test", "emailLowerCase": "one@invalid.test", "token": "session", "roles": bson.A{"staff"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := otherDB.Collection("rbac-roles").InsertOne(otherCtx, bson.M{"roleName": "staff", "apiPathPermissions": bson.A{path}}); err != nil {
		t.Fatal(err)
	}
	otherServer := fixtures.Start(t, "dev", otherDB)
	counter := func(signal, operation, outcome string) int {
		t.Helper()
		res, e := server.Client().Get("http://" + addr + "/metrics")
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		body, e := io.ReadAll(res.Body)
		if e != nil {
			t.Fatal(e)
		}
		key := fmt.Sprintf("dokidoki_observations_total{operation=%q,outcome=%q,signal=%q} ", operation, outcome, signal)
		for line := range strings.SplitSeq(string(body), "\n") {
			if raw, ok := strings.CutPrefix(line, key); ok {
				v, e := strconv.Atoi(raw)
				if e != nil {
					t.Fatal(e)
				}
				return v
			}
		}
		return 0
	}
	await := func(op, out string, n int) {
		t.Helper()
		until := time.Now().Add(5 * time.Second)
		for counter("mongo.command", op, out) < n {
			if time.Now().After(until) {
				t.Fatalf("timed out waiting for %s/%s >= %d", op, out, n)
			}
			time.Sleep(time.Millisecond)
		}
	}
	type result struct {
		status int
		body   string
		err    error
	}
	issue := func(c context.Context, uuid, token string) <-chan result {
		ch := make(chan result, 1)
		go func() {
			req, e := http.NewRequestWithContext(c, http.MethodPost, server.URL+path, nil)
			if e != nil {
				ch <- result{err: e}
				return
			}
			fixtures.SetSession(req, uuid, token)
			res, e := server.Client().Do(req)
			if e != nil {
				ch <- result{err: e}
				return
			}
			defer res.Body.Close()
			raw, e := io.ReadAll(res.Body)
			ch <- result{res.StatusCode, string(raw), e}
		}()
		return ch
	}
	take := func(ch <-chan result) result {
		t.Helper()
		select {
		case r := <-ch:
			return r
		case <-time.After(5 * time.Second):
			t.Fatal("request did not finish")
			return result{}
		}
	}
	// Hold a real transaction on one account so the active rotation must retry.
	blocker, e := db.Client().StartSession()
	if e != nil {
		t.Fatal(e)
	}
	defer blocker.EndSession(ctx)
	if e = blocker.StartTransaction(); e != nil {
		t.Fatal(e)
	}
	e = mongo.WithSession(ctx, blocker, func(tx context.Context) error {
		_, e := users.UpdateOne(tx, bson.M{"_id": 0}, bson.M{"$set": bson.M{"block": true}})
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	active := issue(ctx, "active", "session-active")
	await("transaction.write", "error", 1)
	// An active bulk write on the first application cannot occupy another instance's lane.
	req, err := http.NewRequestWithContext(otherCtx, http.MethodPost, otherServer.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	fixtures.SetSession(req, "independent", "session")
	reply, err := otherServer.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(reply.Body)
	_ = reply.Body.Close()
	if err != nil || reply.StatusCode != 200 || !strings.Contains(string(body), "一共轮换了 1 条用户数据") {
		t.Fatal("second application was blocked by first")
	}
	ping, err := server.Client().Get(server.URL + "/readyz")
	if err != nil {
		t.Fatal(err)
	}
	_ = ping.Body.Close()
	if ping.StatusCode != 200 {
		t.Fatal("ready check stalled during rotation")
	}
	before := counter("mongo.command", "read", "ok")
	role := issue(ctx, "lose-role", "session-lose-role")
	expired := issue(ctx, "lose-session", "session-lose-session")
	const waiters = 8
	waitCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var canceled []<-chan result
	for range waiters {
		canceled = append(canceled, issue(waitCtx, "canceled", "session-canceled"))
	}
	// Two completed reads are the existing path and session proofs of each waiter.
	await("read", "ok", before+2*(2+waiters))
	if got := take(issue(ctx, "active", "expired")); got.status != 200 || !strings.Contains(got.body, "非法用户") {
		t.Fatal("invalid session occupied the channel")
	}
	if got := take(issue(ctx, "missing", "irrelevant")); got.status != 403 {
		t.Fatal("missing role occupied the channel")
	}
	cancel()
	for _, ch := range canceled {
		if got := take(ch); got.err == nil {
			t.Fatal("canceled request unexpectedly completed")
		}
	}
	if _, e = users.UpdateOne(ctx, bson.M{"UUID": "lose-role"}, bson.M{"$set": bson.M{"roles": bson.A{}}}); e != nil {
		t.Fatal(e)
	}
	if _, e = users.UpdateOne(ctx, bson.M{"UUID": "lose-session"}, bson.M{"$set": bson.M{"token": "replaced"}}); e != nil {
		t.Fatal(e)
	}
	if e = blocker.AbortTransaction(ctx); e != nil {
		t.Fatal(e)
	}
	if got := take(active); got.err != nil || got.status != 200 || !strings.Contains(got.body, "一共轮换了 4 条用户数据") {
		t.Fatalf("original rotation result: %v, %d", got.err, got.status)
	}
	if got := take(role); got.err != nil || got.status != 403 || !strings.Contains(got.body, "权限不足") {
		t.Fatal("queued role revocation lost its denial")
	}
	if got := take(expired); got.err != nil || got.status != 200 || !strings.Contains(got.body, "非法用户") {
		t.Fatal("queued expired session lost its rejection")
	}
	if got := counter("mongo.command", "commit", "ok"); got != 1 {
		t.Fatalf("committed rotations %d, want exactly one", got)
	}
	// The same instance remains usable after all waiters have departed.
	if res := take(issue(ctx, "active", "session-active")); res.err != nil || !strings.Contains(res.body, "一共轮换了 4 条用户数据") {
		t.Fatal("lane did not release")
	}
	if got := counter("mongo.command", "commit", "ok"); got != 2 {
		t.Fatalf("unexpected replay after cancellation: %d commits", got)
	}
	// Active + two revoked + eight canceled + final successful request.
	// Invalid sessions/paths never reach Origin and delayed rechecks do not charge it twice.
	if got := counter("admission.origin", "guarded", "absent"); got != 4+waiters {
		t.Fatalf("expected exactly one Origin decision per authenticated request, got %d", got)
	}

}
