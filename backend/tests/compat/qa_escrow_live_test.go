package compat_test

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
)

func TestQAEscrowLiveSettlementRecovery(t *testing.T) {
	srv := fixtures.StartZeroConfig(t, "dev", nil)
	checkEscrowRecovery(t, srv, srv)
}

func TestQAEscrowLiveTwoMongoServers(t *testing.T) {
	_, db := mongotest.MongoDatabase(t, 0)
	first := fixtures.Start(t, "dev", db)
	second := fixtures.Start(t, "dev", db)
	checkEscrowRecovery(t, first, second)
}

func checkEscrowRecovery(t *testing.T, srv, other *fixtures.Server) {
	t.Helper()
	ctx := t.Context()
	ds := srv.DataStore(t)
	asker := seedUserWithSession(t, ctx, ds, 501, nil)
	alice := seedUserWithSession(t, ctx, ds, 502, nil)
	bob := seedUserWithSession(t, ctx, ds, 503, nil)
	accounts := ds.Collection("growth-coin-accounts")
	if err := accounts.InsertOne(ctx, datastore.Document{
		"_id": asker.accountID, "accountId": asker.accountID, "balance": int64(100), "totalCredited": int64(100),
		"totalDebited": int64(0), "version": int64(1), "updatedAt": time.Now().UnixMilli(),
	}); err != nil {
		t.Fatal(err)
	}
	call := func(method, path string, u seededUser, payload any, want int) map[string]any {
		t.Helper()
		status, _, body := doJSON(t, srv, method, path, u.token, payload, nil)
		if status != want {
			t.Fatalf("%s %s returned %d %v, want %d", method, path, status, body, want)
		}
		data, _ := body["data"].(map[string]any)
		return data
	}
	const questions = "/api/v1/questions"
	q := call(http.MethodPost, questions, asker, map[string]any{"title": "How do I inspect a transaction?", "bodyMarkdown": "Please show an example.", "bountyCoins": 30}, http.StatusCreated)
	qid, _ := q["questionId"].(string)
	if qid == "" || q["bountyStatus"] != "held" {
		t.Fatalf("missing escrow: %+v", q)
	}
	path := questions + "/" + qid
	answer := func(u seededUser) string {
		data := call(http.MethodPost, path+"/answers", u, map[string]any{"bodyMarkdown": "Review the ledger for " + u.username}, http.StatusCreated)
		id, _ := data["answerId"].(string)
		if id == "" {
			t.Fatalf("missing answer: %+v", data)
		}
		return id
	}
	a, b := answer(alice), answer(bob)
	call(http.MethodPost, path+"/accept-answer", asker, map[string]any{"answerId": a}, http.StatusOK)
	// Restore only QA to the state before projection, after the ledger has committed.
	reset := func(collection, field, id string, mut datastore.Mutation) {
		t.Helper()
		r, err := ds.Collection(collection).UpdateOne(ctx, datastore.Eq(field, id), mut, false)
		if err != nil || r.Matched != 1 {
			t.Fatalf("rollback fixture %s: %+v %v", collection, r, err)
		}
	}
	reset("qa-questions", "questionId", qid, datastore.NewMutation().Set("status", "open").Set("bountyStatus", "held").Unset("acceptedAnswerId").Unset("bountyPayouts"))
	reset("qa-answers", "answerId", a, datastore.NewMutation().Set("accepted", false))
	call(http.MethodPost, path+"/accept-answer", asker, map[string]any{"answerId": b}, http.StatusConflict)
	detail := call(http.MethodGet, path, asker, nil, http.StatusOK)
	payouts, _ := detail["bountyPayouts"].([]any)
	if detail["acceptedAnswerId"] != a || detail["bountyStatus"] != "settled_accepted" || len(payouts) != 1 {
		t.Fatalf("recovered details: %v", detail)
	}
	award, _ := payouts[0].(map[string]any)
	if award["answerId"] != a || award["amount"] != float64(30) {
		t.Fatalf("award: %v", award)
	}
	check := func(collection string, filter datastore.Filter, want int64) {
		t.Helper()
		n, err := ds.Collection(collection).Count(ctx, filter)
		if err != nil || n != want {
			t.Fatalf("%s: matched %d, want %d, err=%v", collection, n, want, err)
		}
	}
	check("growth-coin-accounts", datastore.And(datastore.Eq("accountId", asker.accountID), datastore.Eq("balance", int64(70))), 1)
	check("growth-coin-accounts", datastore.And(datastore.Eq("accountId", alice.accountID), datastore.Eq("balance", int64(30))), 1)
	check("growth-coin-accounts", datastore.Eq("accountId", bob.accountID), 0)
	check("growth-coin-escrows", datastore.And(datastore.Eq("refId", qid), datastore.Eq("status", "settled")), 1)
	check("growth-coin-journal", datastore.Eq("refId", qid), 2)
	check("growth-coin-journal", datastore.And(datastore.Eq("refId", qid), datastore.Eq("creditAccount", alice.accountID), datastore.Eq("amount", int64(30))), 1)
	check("qa-answers", datastore.And(datastore.Eq("questionId", qid), datastore.Eq("accepted", true)), 1)

	// Simultaneous attempts traverse the full product routes, both stores and the ledger.
	q = call(http.MethodPost, questions, asker, map[string]any{"title": "Which answer wins a race?", "bodyMarkdown": "Only one answer should receive the bounty.", "bountyCoins": 20}, http.StatusCreated)
	qid, _ = q["questionId"].(string)
	path = questions + "/" + qid
	a, b = answer(alice), answer(bob)
	type attempt struct {
		id     string
		status int
		err    error
	}
	results := make(chan attempt, 2)
	start := make(chan struct{})
	for id, site := range map[string]*fixtures.Server{a: srv, b: other} {
		go func() {
			<-start
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, site.URL+path+"/accept-answer", strings.NewReader(`{"answerId":"`+id+`"}`))
			if err != nil {
				results <- attempt{id: id, err: err}
				return
			}
			req.Header.Set("Authorization", "Bearer "+asker.token)
			req.Header.Set("Content-Type", "application/json")
			resp, err := site.Client().Do(req)
			if err != nil {
				results <- attempt{id: id, err: err}
				return
			}
			results <- attempt{id: id, status: resp.StatusCode, err: resp.Body.Close()}
		}()
	}
	close(start)
	winner, loser := <-results, <-results
	if winner.status != http.StatusOK {
		winner, loser = loser, winner
	}
	if winner.err != nil || loser.err != nil || winner.status != http.StatusOK || loser.status != http.StatusConflict {
		t.Fatalf("racing answers: %+v / %+v", winner, loser)
	}
	recipient := alice.accountID
	if winner.id == b {
		recipient = bob.accountID
	}
	detail = call(http.MethodGet, path, asker, nil, http.StatusOK)
	if detail["acceptedAnswerId"] != winner.id {
		t.Fatalf("accepted answer disagrees with HTTP result: %v", detail)
	}
	check("growth-coin-journal", datastore.Eq("refId", qid), 2)
	check("growth-coin-journal", datastore.And(datastore.Eq("refId", qid), datastore.Eq("creditAccount", recipient), datastore.Eq("amount", int64(20))), 1)
	check("growth-coin-accounts", datastore.And(datastore.Eq("accountId", asker.accountID), datastore.Eq("balance", int64(50))), 1)
}

func TestQAEscrowLiveRefundJobs(t *testing.T) {
	srv := fixtures.StartZeroConfig(t, "dev", map[string]string{"JOBS_GENERAL_POLL_INTERVAL": "100ms"})
	ctx := t.Context()
	ds := srv.DataStore(t)
	worker := datastoretest.OpenEndpoint(t, "test.fixture.jobs", storage.Endpoint{ID: "qa_jobs", Driver: "sqlite", Kind: storage.KindRelational, Locality: storage.LocalityEmbeddedLocal, Path: filepath.Join(srv.DataDir, "jobs.db")})
	asker := seedUserWithSession(t, ctx, ds, 504, nil)
	accounts := ds.Collection("growth-coin-accounts")
	if err := accounts.InsertOne(ctx, datastore.Document{
		"_id": asker.accountID, "accountId": asker.accountID, "balance": int64(100), "totalCredited": int64(100),
		"totalDebited": int64(0), "version": int64(1), "updatedAt": time.Now().UnixMilli(),
	}); err != nil {
		t.Fatal(err)
	}
	create := func(title string) string {
		t.Helper()
		status, _, body := doJSON(t, srv, http.MethodPost, "/api/v1/questions", asker.token, map[string]any{"title": title, "bodyMarkdown": "Refund an unfinished bounty.", "bountyCoins": 20}, nil)
		q, _ := body["data"].(map[string]any)
		id, _ := q["questionId"].(string)
		if status != http.StatusCreated || id == "" {
			t.Fatalf("create refund fixture: %d %v", status, body)
		}
		return id
	}
	orphan := create("The insert failed after the hold")
	deleted := create("A moderator removed this question")
	questions := ds.Collection("qa-questions")
	if count, err := questions.DeleteOne(ctx, datastore.Eq("questionId", orphan)); err != nil || count != 1 {
		t.Fatalf("orphan fixture: %d %v", count, err)
	}
	mutate := func(col datastore.Collection, filter datastore.Filter, mut datastore.Mutation) {
		t.Helper()
		result, err := col.UpdateOne(ctx, filter, mut, false)
		if err != nil || result.Matched != 1 {
			t.Fatalf("update %s: %+v %v", col.Name(), result, err)
		}
	}
	mutate(questions, datastore.Eq("questionId", deleted), datastore.NewMutation().Set("status", "deleted"))
	mutate(ds.Collection("growth-coin-escrows"), datastore.Eq("refId", orphan), datastore.NewMutation().Set("createdAt", time.Now().Add(-time.Hour).UnixMilli()))
	// Release a delayed expiry and a sweep together. Both may observe the removed question.
	queue := worker.Collection("system-jobs")
	runAt := time.Now().UTC().Add(-time.Second)
	mutate(queue, datastore.Eq("dedupeKey", "qa:bounty-expire:"+orphan), datastore.NewMutation().Set("kind", "qa.bounty-sweep").Set("runAt", runAt))
	mutate(queue, datastore.Eq("dedupeKey", "qa:bounty-expire:"+deleted), datastore.NewMutation().Set("runAt", runAt))
	deadline := time.NewTimer(20 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		n, err := queue.Count(ctx, datastore.And(datastore.InAny("dedupeKey", "qa:bounty-expire:"+orphan, "qa:bounty-expire:"+deleted), datastore.Eq("status", "succeeded")))
		if err != nil {
			t.Fatal(err)
		}
		if n == 2 {
			break
		}
		select {
		case <-tick.C:
		case <-deadline.C:
			t.Fatalf("only %d/2 jobs finished", n)
		}
	}
	check := func(collection string, filter datastore.Filter, want int64) {
		t.Helper()
		n, err := ds.Collection(collection).Count(ctx, filter)
		if err != nil || n != want {
			t.Fatalf("%s matched %d want %d: %v", collection, n, want, err)
		}
	}
	check("growth-coin-accounts", datastore.And(datastore.Eq("accountId", asker.accountID), datastore.Eq("balance", int64(100))), 1)
	check("qa-questions", datastore.And(datastore.Eq("questionId", deleted), datastore.Eq("status", "deleted"), datastore.Eq("bountyStatus", "refunded")), 1)
	for _, id := range []string{orphan, deleted} {
		check("growth-coin-escrows", datastore.And(datastore.Eq("refId", id), datastore.Eq("status", "refunded")), 1)
		check("growth-coin-journal", datastore.Eq("refId", id), 2)
	}
}
