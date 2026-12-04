package compat_test

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestVideoIndexOperatorAndWorkerRecoverLegacyInventory(t *testing.T) {
	work := mongotest.PrivateDir(t)
	binary := buildCommand(t, work, "video-index-ops")
	workerBinary := buildCommand(t, work, "video-index-worker")
	replica := mongotest.StartAuthReplica(t)
	// A killed client can leave the fenced Mongo transaction alive after its TCP
	// connection drops. Bound that server-side lifetime in this isolated replica.
	if err := replica.Admin.Database("admin").RunCommand(t.Context(), bson.D{{Key: "setParameter", Value: 1}, {Key: "transactionLifetimeLimitSeconds", Value: 3}}).Err(); err != nil {
		t.Fatal("set fixture transaction lifetime")
	}
	db := replica.Admin.Database("video_repair_release")
	auth := func(user, role string) string {
		secret := rand.Text()
		if db.RunCommand(t.Context(), bson.D{{Key: "createUser", Value: user}, {Key: "pwd", Value: secret}, {Key: "roles", Value: bson.A{role}}}).Err() != nil {
			t.Fatal("fixture identity creation failed")
		}
		return replica.CredentialURI(db.Name(), user, secret)
	}
	reader, writer := auth("inspect", "read"), auth("repair", "readWrite")
	config := map[string]string{"MONGODB_NAME": db.Name(), "MONGODB_URI": writer,
		"VIDEO_INDEX_REPAIR_POLL": "40ms", "VIDEO_INDEX_REPAIR_HOLD": "100ms", "VIDEO_INDEX_REPAIR_LEASE": "4s", "VIDEO_INDEX_REPAIR_ATTEMPT_TIMEOUT": "2s", "VIDEO_INDEX_REPAIR_INVENTORY_INTERVAL": "80ms"}
	operator := func(scenario, uri, action, id string, wantOK bool) {
		t.Helper()
		child := exec.CommandContext(t.Context(), binary)
		child.Dir = work
		child.Env = append(testcheckout.RuntimeEnv(), "MONGODB_URI="+uri, "MONGODB_NAME="+db.Name(), "VIDEO_INDEX_REPAIR_ACTION="+action)
		if id != "" {
			child.Env = append(child.Env, "VIDEO_INDEX_REPAIR_ID="+id)
		}
		var capture processReport
		capture.attach(child)
		err := child.Run()
		capture.check(t, "video-"+scenario, err, uri, "mongodb://", "invalid-private-input")
		if (err == nil) != wantOK || (wantOK && !json.Valid(capture.stdout.Bytes())) {
			t.Fatalf("unexpected operator result for %s", action)
		}
	}
	names := func() int {
		rows, err := db.ListCollectionNames(t.Context(), bson.M{})
		if err != nil {
			t.Fatal("list collections")
		}
		return len(rows)
	}
	before := names()
	operator("status", reader, "status", "", true)
	operator("manual-empty", reader, "manual", "", true)
	operator("invalid-action", reader, "invalid-private-input", "", false)
	if names() != before {
		t.Fatal("read-only status created collection")
	}
	sampledAt := time.Date(2023, 1, 2, 3, 4, 5, 678000000, time.UTC)
	workRows := db.Collection("video-index-repairs")
	cursorRows := db.Collection("video-index-repair-inventory")
	if _, err := workRows.InsertOne(t.Context(), bson.M{"_id": int64(1234), "state": "waiting", "waitingSince": sampledAt}); err != nil {
		t.Fatal("seed status count")
	}
	if _, err := cursorRows.InsertOne(t.Context(), bson.M{"_id": "sweep", "source": 1, "revision": 4, "advancedAt": sampledAt}); err != nil {
		t.Fatal("seed inventory status")
	}
	operator("status-active", reader, "status", "", true)
	if _, err := workRows.DeleteOne(t.Context(), bson.M{"_id": 1234}); err != nil {
		t.Fatal("clear status sample")
	}
	if _, err := cursorRows.DeleteOne(t.Context(), bson.M{"_id": "sweep"}); err != nil {
		t.Fatal("clear status checkpoint")
	}
	for col, row := range map[string]bson.M{"videos": {"videoId": int32(41), "pendingReview": false, "title": "published"}, "removed-videos": {"videoId": int64(42)}} {
		if _, err := db.Collection(col).InsertOne(t.Context(), row); err != nil {
			t.Fatal("seed inventory")
		}
	}
	operator("inventory-denied", reader, "inventory", "", false)
	operator("inventory", writer, "inventory", "", true)
	operator("replay-missing", writer, "replay", "123", true)
	if _, err := workRows.InsertOne(t.Context(), bson.M{"_id": int64(123), "state": "manual", "generation": int64(8), "attempts": 5, "reason": "upstream"}); err != nil {
		t.Fatal("seed manual decision")
	}
	operator("manual-item", reader, "manual", "", true)
	var extra []any
	for id := 124; id <= 155; id++ {
		extra = append(extra, bson.M{"_id": int64(id), "state": "manual", "attempts": 3, "reason": "invalid-private-input"})
	}
	if _, err := workRows.InsertMany(t.Context(), extra); err != nil {
		t.Fatal("seed manual page")
	}
	operator("manual-page", reader, "manual", "", true)
	operator("manual-tail", reader, "manual", "154", true)
	if _, err := workRows.DeleteMany(t.Context(), bson.M{"_id": bson.M{"$gte": 124, "$lte": 155}}); err != nil {
		t.Fatal("clear manual page")
	}

	operator("replay-denied", reader, "replay", "123", false)
	operator("replay", writer, "replay", "123", true)
	var reset struct {
		State      string
		Attempts   int
		Generation int64
	}
	if err := workRows.FindOne(t.Context(), bson.M{"_id": 123}).Decode(&reset); err != nil || reset.State != "waiting" || reset.Attempts != 0 || reset.Generation != 9 {
		t.Fatal("manual replay failed to advance generation and reset attempts")
	}
	if _, err := workRows.DeleteOne(t.Context(), bson.M{"_id": 123}); err != nil {
		t.Fatal("clear isolated manual sample")
	}
	var published, archived atomic.Bool
	var attempts atomic.Int64
	claimed := make(chan struct{})
	reclaimed := make(chan struct{})
	resume := make(chan struct{})

	archived.Store(true)
	secret := rand.Text()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pwd, ok := r.BasicAuth(); !ok || pwd != secret || r.URL.Query().Get("refresh") != "true" {
			w.WriteHeader(403)
			return
		}
		switch {
		case r.Method == "PUT" && r.URL.Path == "/fixture/_doc/41":
			var row struct {
				KVID  int
				Title string
			}
			if json.NewDecoder(r.Body).Decode(&row) != nil || row.KVID != 41 || row.Title != "published" {
				w.WriteHeader(400)
				return
			}
			switch attempts.Add(1) {
			case 1:
				close(claimed)
				<-r.Context().Done()
				return
			case 2:
				close(reclaimed)
				select {
				case <-resume:
				case <-r.Context().Done():
					return
				}
			}
			published.Store(true)
			w.Write([]byte(`{"result":"updated"}`))
		case r.Method == "POST" && r.URL.Path == "/fixture/_delete_by_query":
			var filter struct {
				Query struct{ Term struct{ KVID int } }
			}
			if json.NewDecoder(r.Body).Decode(&filter) != nil || filter.Query.Term.KVID != 42 {
				w.WriteHeader(400)
				return
			}
			archived.Store(false)
			w.Write([]byte(`{"deleted":1}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(upstream.Close)
	command := func() *exec.Cmd {
		child := exec.CommandContext(t.Context(), workerBinary)
		child.Dir = work
		child.Env = testcheckout.RuntimeEnv()
		for k, v := range config {
			child.Env = append(child.Env, k+"="+v)
		}
		return child
	}
	checkStartFailure := func(scenario string) {
		t.Helper()
		child := command()
		var capture processReport
		capture.attach(child)
		err := child.Run()
		capture.check(t, "worker-"+scenario, err, "mongodb://", secret, "invalid-private-input")
		if err == nil {
			t.Fatal("worker started with invalid dependencies")
		}
	}
	config["VIDEO_INDEX_REPAIR_POLL"] = "invalid-private-input"
	checkStartFailure("invalid-poll")
	config["VIDEO_INDEX_REPAIR_POLL"] = "40ms"
	checkStartFailure("missing-search")
	config["ELASTICSEARCH_CLUSTER_HOST"] = upstream.URL
	config["ELASTICSEARCH_ADMIN_USERNAME"] = "fixture"
	config["ELASTICSEARCH_ADMIN_PASSWORD"] = secret
	config["ELASTICSEARCH_VIDEO_INDEX"] = "fixture"

	type workerProcess struct {
		cmd    *exec.Cmd
		report processReport
		done   chan struct{}
		exit   error
	}
	start := func() *workerProcess {
		t.Helper()
		p := &workerProcess{cmd: command(), done: make(chan struct{})}
		testcheckout.ConfigureInterrupt(p.cmd)
		p.report.attach(p.cmd)
		if err := p.cmd.Start(); err != nil {
			t.Fatal("start worker executable", err)
		}
		go func() { p.exit = p.cmd.Wait(); close(p.done) }()
		t.Cleanup(func() { _ = p.cmd.Process.Kill(); <-p.done })
		return p
	}
	first := start()
	select {
	case <-claimed:
	case <-first.done:
		t.Fatal("worker exited before its first search write")
	case <-time.After(22 * time.Second):
		t.Fatal("worker failed to claim the restored video")
	}
	var lost struct {
		State    string
		Token    bson.ObjectID
		Attempts int
	}
	if err := workRows.FindOne(t.Context(), bson.M{"_id": 41}).Decode(&lost); err != nil || lost.State != "running" || lost.Token.IsZero() || lost.Attempts != 1 {
		t.Fatal("search write did not have a durable first claim")
	}
	if err := first.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	<-first.done
	first.report.check(t, "worker-killed", first.exit, "mongodb://", secret)
	second := start()
	select {
	case <-reclaimed:
	case <-second.done:
		t.Fatal("replacement worker exited before reclaim")
	case <-time.After(22 * time.Second):
		t.Fatal("replacement worker did not reclaim an expired lease")
	}
	var takeover struct {
		State    string
		Token    bson.ObjectID
		Attempts int
	}
	if err := workRows.FindOne(t.Context(), bson.M{"_id": 41}).Decode(&takeover); err != nil || takeover.State != "running" || takeover.Token.IsZero() || takeover.Token == lost.Token || takeover.Attempts <= lost.Attempts {
		t.Fatal("replacement worker did not acquire its own durable claim")
	}
	close(resume)
	wait := func(round int) {
		t.Helper()
		end := time.Now().Add(22 * time.Second)
		for time.Now().Before(end) {
			if published.Load() && !archived.Load() {
				return
			}
			time.Sleep(25 * time.Millisecond)
		}
		var state struct {
			State, Reason string
			Attempts      int
		}
		_ = workRows.FindOne(t.Context(), bson.M{"_id": 41}).Decode(&state)
		t.Fatalf("inventory round %d: public=%t archived=%t state=%q reason=%q attempts=%d", round, published.Load(), archived.Load(), state.State, state.Reason, state.Attempts)
	}
	wait(1)
	// The remote system can apply an old request even after the sender stopped waiting.
	// No HTTP action or manual enrollment follows this deliberately late completion.
	archived.Store(true)
	published.Store(false)
	wait(2)
	if err := testcheckout.Interrupt(second.cmd); err != nil {
		t.Fatal("signal worker", err)
	}
	select {
	case <-second.done:
	case <-time.After(30 * time.Second):
		t.Fatal("worker failed to drain after a process signal")
	}
	second.report.check(t, "worker-drain", second.exit, "mongodb://", secret)
	if second.exit != nil {
		t.Fatal("worker failed to drain")
	}
	// Read status after draining. Counts and checkpoint position depend on the
	// last completed inventory page, so compare them with the persisted results.
	var committed struct {
		Source     int
		Revision   int64
		AdvancedAt time.Time
	}
	if err := cursorRows.FindOne(t.Context(), bson.M{"_id": "sweep"}).Decode(&committed); err != nil || committed.Revision < 2 || committed.AdvancedAt.IsZero() {
		t.Fatal("worker lost inventory progress")
	}
	child := exec.CommandContext(t.Context(), binary)
	child.Dir = work
	child.Env = append(testcheckout.RuntimeEnv(), "MONGODB_URI="+reader, "MONGODB_NAME="+db.Name(), "VIDEO_INDEX_REPAIR_ACTION=status")
	var status processReport
	status.attach(child)
	if err := child.Run(); err != nil || status.stderr.Len() != 0 {
		t.Fatal("status failed after drain")
	}
	var after struct {
		Status struct {
			Inventory struct {
				Source     string
				Revision   int64
				AdvancedAt time.Time
			}
			Waiting, Running, Manual, Clean int64
		}
	}
	if err := json.Unmarshal(status.stdout.Bytes(), &after); err != nil || after.Status.Inventory.Revision != committed.Revision || !after.Status.Inventory.AdvancedAt.Equal(committed.AdvancedAt) || after.Status.Inventory.Source != []string{"videos", "removed-videos", "video-index-repairs"}[committed.Source] || after.Status.Waiting+after.Status.Running+after.Status.Clean != 2 || after.Status.Manual != 0 {
		t.Fatal("recovered status disagrees with the committed inventory")
	}
}
