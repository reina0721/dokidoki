package integration_test

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/api"
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/principals"
	"github.com/reina0721/dokidoki/backend/tests/compat/testsupport"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestVideoVoteRoutesMongo(t *testing.T) {
	ctx, db := testsupport.VideoDatabase(t)
	adapter := mongoadapters.ForDatabase(db)
	accounts := principals.New(t, adapter)
	reader, err := votes.BindVoteReader(votes.SummaryInputs{Connection: adapter.Connection(), Accounts: accounts})
	if err != nil {
		t.Fatal(err)
	}
	sum, err := votes.SelectSummary(reader)
	if err != nil {
		t.Fatal(err)
	}
	ledger := persistence.Ledger{DB: adapter.Connection(), Tx: adapter, Locks: accounts}
	paths := []string{"/video/upvote", "/video/downvote", "/video/upvote/cancel", "/video/downvote/cancel"}
	_, err = db.Collection("rbac-roles").InsertOne(ctx, bson.M{"roleName": "member", "apiPathPermissions": paths})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Collection("user-auths").InsertOne(ctx, bson.M{"uid": 7, "UUID": "alice", "token": "valid", "roles": bson.A{"member"}, "_blockWriteLock": "previous value"})
	if err != nil {
		t.Fatal(err)
	}
	r := fixtures.Start(t, "dev", db)
	for _, tc := range []struct{ method, path, message string }{
		{"POST", "/video/upvote", "视频点赞失败，用户校验未通过"}, {"POST", "/video/downvote", "视频点踩失败，用户校验未通过"},
		{"DELETE", "/video/upvote/cancel", "取消视频点赞失败，用户校验未通过"}, {"DELETE", "/video/downvote/cancel", "取消视频点踩失败，用户校验未通过"}} {
		status, headers, raw, err := testsupport.RequestWithHeaders(t.Context(), r.Client(), r.URL, tc.method, tc.path, `{"videoId":10}`, "uuid=alice; token=stale")
		want := "{\"message\":\"" + tc.message + "\",\"success\":false}\n"
		if err != nil || status != 200 || len(headers.Values("Cache-Control")) != 0 || headers.Get("Content-Type") != "application/json; charset=utf-8" || string(raw) != want {
			t.Fatalf("stale session: status %d, content-type %q, cache %v, body %q, err %v", status, headers.Get("Content-Type"), headers.Values("Cache-Control"), raw, err)
		}
	}
	const cookie = "uuid=alice; token=valid; uid=999"
	const body = `{"videoId":" 10raw"}`
	vote := func(index int, success bool, count float64) {
		t.Helper()
		method := "POST"
		if index > 1 {
			method = "DELETE"
		}
		out := testsupport.CallSiteJSON(t, r.Client(), r.URL, method, paths[index], body, cookie, success)
		k := "videoUpvoteCount"
		if index%2 == 1 {
			k = "videoDownvoteCount"
		}
		if success && out[k] != count {
			t.Fatal(out)
		}
		if !success && len(out) != 2 {
			t.Fatal(out)
		}
	}
	bad := testsupport.CallSiteJSON(t, r.Client(), r.URL, "POST", paths[0], `{"videoId":0}`, "uuid=alice; token=stale", false)
	if !strings.Contains(bad["message"].(string), "参数异常") {
		t.Fatal(bad)
	}
	bad = testsupport.CallSiteJSON(t, r.Client(), r.URL, "POST", paths[0], body, "uuid=alice; token=stale", false)
	if !strings.Contains(bad["message"].(string), "用户校验未通过") {
		t.Fatal(bad)
	}
	// The source accepts votes on positive video IDs without a videos record.
	vote(0, true, 1)
	vote(0, false, 0)
	vote(1, true, 1)
	vote(0, true, 1)
	vote(3, false, 0)
	vote(2, true, 0)
	vote(2, false, 0)
	// A legacy UID-only row is visible in details and can be cancelled.
	_, err = db.Collection("video-downvotes").InsertOne(ctx, bson.M{"videoId": 10, "uid": 7, "invalidFlag": false})
	if err != nil {
		t.Fatal(err)
	}
	summary, err := sum.Votes(ctx, 10, "alice")
	if err != nil || !summary.Downvoted || summary.Downvotes != 1 || summary.Upvoted {
		t.Fatalf("summary %+v %v", summary, err)
	}
	vote(3, true, 0)
	_, err = db.Collection("video-upvotes").InsertOne(ctx, bson.M{"videoId": 10, "UUID": "bob", "uid": 8, "invalidFlag": false})
	if err != nil {
		t.Fatal(err)
	}
	vote(0, true, 2)
	summary, err = sum.Votes(ctx, 10, "")
	if err != nil || summary.Upvoted || summary.Upvotes != 2 || summary.Downvotes != 0 {
		t.Fatalf("anonymous summary %+v %v", summary, err)
	}
	// First writes to opposite collections must conflict even when neither row
	// existed at transaction start. Repeated writes can only create one row per sign.
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := ledger.ChangeVideoVote(ctx, 42, "alice", "valid", i%2 == 0, false)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil && !errors.Is(err, api.ErrExists) {
			t.Fatal(err)
		}
	}
	summary, err = sum.Votes(ctx, 42, "alice")
	if err != nil || summary.Upvotes+summary.Downvotes != 1 || summary.Upvoted == summary.Downvoted {
		t.Fatalf("concurrent summary %+v %v", summary, err)
	}
	for _, name := range []string{"video-upvotes", "video-downvotes"} {
		count, err := db.Collection(name).CountDocuments(ctx, bson.M{"videoId": 42, "UUID": "alice"})
		if err != nil || count != 1 {
			t.Fatalf("%s %d (%v)", name, count, err)
		}
	}
	if err := db.Collection("user-auths").FindOne(ctx, bson.M{"UUID": "alice", "_blockWriteLock": "previous value"}).Err(); err != nil {
		t.Fatal("owner preimage was not restored", err)
	}
}
