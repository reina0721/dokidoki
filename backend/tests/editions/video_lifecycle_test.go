package editions_test

import (
	"encoding/json"
	"fmt"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
	"maps"

	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestVideoLifecycleEditions(t *testing.T) {
	for _, edition := range []string{"mongo", "sqlite"} {
		t.Run(edition, func(t *testing.T) {
			v := &videoRelease{edition: edition}
			build := func(kind, cmd, profile string, needed []string, prepare ...func(*testing.T, string)) string {
				return buildEditionCommand(t, edition, cmd, profile, filepath.Join("testdata", edition, "video-"+kind+".json"), needed, prepare...)
			}
			adapters := []string{"extensions/domains/video/videos/adapters/" + edition, "extensions/system/" + edition}
			v.server = build("server", "server", "serverfull", adapters)
			v.worker = build("worker", "video-index-worker", "videoindexworker", adapters)
			v.ops = build("ops", "video-index-ops", "videoindexops", adapters)
			v.maintenance = build("maintenance", "data-maintenance", "datamaintain", adapters)
			v.db = identityStorage(t, edition)
			v.up = videoUpstream(t)
			v.images = newLibraryMediaPeer(t)
			v.env = slices.Concat(v.db.Writer, v.db.Audit, v.up.env(), v.images.env(), []string{"AUDIT_DESTINATION_ID=video-lifecycle", "AUDIT_RETENTION_DAYS=30", "AUDIT_JOURNAL_PATH=" + filepath.Join(testcheckout.PrivateDir(t), "audit.db"), "CORS_ALLOWED_ORIGINS=https://community.example", "ADMISSION_ALLOWED_ORIGINS=https://community.example", "ADMISSION_ENFORCE_ORIGIN=guarded"})
			v.start(t)
			v.db.seedVideo(t)
			assets := libraryMedia(t, v.s, v.db, v.images)
			secondPart := transferVideoBytes(t, v.s, v.images, []byte("a different second part for the application"))
			if assets.Stream == secondPart {
				t.Fatal("distinct TUS grants produced same media ID")
			}
			payload := func(title string) map[string]any {
				return map[string]any{"title": title, "videoPart": []any{map[string]any{"id": 0, "videoPartTitle": "Part one", "link": assets.Stream}, map[string]any{"id": 1, "videoPartTitle": "Part two", "link": secondPart}}, "image": assets.Cover, "uploaderId": 1, "duration": 3.5, "videoCategory": "music", "copyright": "original", "originalAuthor": "Author", "originalLink": "source", "pushToFeed": true, "ensureOriginal": true, "videoTagList": []any{}}
			}
			post := func(title string) int64 {
				t.Helper()
				out := v.s.call(t, true, "POST", "/video/upload", payload(title), "reader")
				return value[int64](t, out["videoId"])
			}
			v.db.video("reject-stream-reference", 0)
			v.s.call(t, false, "POST", "/video/upload", payload("rolled back"), "reader")
			if s := v.db.video("state", 1); s.Live || s.Counter != 0 || s.References != 0 {
				t.Fatal("failed part reference persisted a submission", s)
			}
			v.db.video("allow-stream-reference", 0)
			id := post("Edition song")
			if first := v.db.video("state", id); !first.Live || !first.Pending || first.Archived || first.Counter != id || first.Image != assets.Cover || first.Part != assets.Stream || first.References != 3 || first.ImageSource != "pending" || first.PartSource != "historical" {
				t.Fatalf("persisted pending submission %+v", first)
			}
			v.s.call(t, true, "POST", "/feed/following", map[string]int{"followingUid": 1}, "second")
			v.s.call(t, true, "GET", "/video/pending", nil, "reader")
			v.feedCount(t, id, 0)
			v.up.setFailure(true)
			r := v.review(t, id, false, false)
			if !strings.Contains(value[string](t, r["message"]), "请求更新时出错") {
				t.Fatal(r)
			}
			if s := v.db.video("state", id); !s.Pending || s.Generation <= 0 || s.Intent != "waiting" || v.up.has(id) {
				t.Fatal("clear ES rejection", s)
			}
			v.up.setFailure(false)
			v.review(t, id, false, true)
			if s := v.db.video("state", id); s.Pending || s.Intent != "clean" || !v.up.has(id) {
				t.Fatal("successful approval", s)
			}
			v.feedCount(t, id, 1)
			v.detailAndProgress(t, id)
			// The bound account can rotate while the external projection waits. A
			// committed rotation prevents phase three from publishing on its old token.
			v.server = build("server", "server", "serverfull", append(slices.Clone(adapters), "extensions/system/videobarrier"), videoBarrierEdition)
			v.p.Stop()
			v.start(t)
			rotation := post("rotation proof")
			g := v.up.arm(t, "remote-done", rotation, 204)
			inflight := v.asyncReview(t, rotation, false)
			g.await(t)
			v.db.video("revoke", 0)
			g.resume()
			wireResult(t, inflight, false)
			v.db.video("restore", 0)
			if s := v.db.video("state", rotation); !s.Pending {
				t.Fatal("old session approved a video", s)
			}
			v.recover(t, rotation, false)
			for _, phase := range []string{"prepared", "remote-written", "remote-done", "finalized"} {
				cutID := post("crash " + phase)
				gate := v.up.arm(t, phase, cutID, 204)
				httpResult := v.asyncReview(t, cutID, false)
				gate.await(t)
				before := v.db.video("state", cutID)
				public := phase == "finalized"
				if before.Generation == 0 || before.Pending == public || before.References != 3 || v.up.has(cutID) != (phase != "prepared") {
					t.Fatalf("wrong pre-kill state at %s: %+v", phase, before)
				}
				v.p.Kill()
				gate.resume()
				lost := <-httpResult
				if lost.err == nil || len(lost.raw) != 0 {
					t.Fatal("killed process returned HTTP confirmation", phase, string(lost.raw))
				}
				t.Logf("killed %s server at %s, generation %d, published=%t", edition, phase, before.Generation, public)
				v.start(t)
				if after := v.db.video("state", cutID); after.Pending == public || after.Generation != before.Generation {
					t.Fatalf("restart changed truth at %s: %+v", phase, after)
				}
				if public {
					if !v.up.has(cutID) {
						t.Fatal("lost committed projection")
					}
				} else {
					v.recover(t, cutID, false)
					if x := v.db.video("state", cutID); !x.Pending {
						t.Fatal("worker completed the user's interrupted approval", x)
					}
				}
			}
			unknown := post("lost commit ack")
			ack := v.up.arm(t, "finalized", unknown, 202)
			result := v.asyncReview(t, unknown, false)
			ack.await(t)
			ack.resume()
			wireResult(t, result, false)
			if s := v.db.video("state", unknown); !s.Live || s.Pending || !v.up.has(unknown) {
				t.Fatal("uncertain response lost committed truth", s)
			}
			v.checkAudit(t, "video.approve", unknown, "unconfirmed")
			v.workerLease(t, post("lost worker"))
			v.staleGeneration(t, id)
			v.manualReplay(t, post("manual recovery"))
			highest := post("archived high water")
			v.review(t, highest, false, true)
			v.review(t, highest, true, true)
			v.review(t, highest, true, false)
			v.videoMaintenance(t, highest)
			v.p.Stop()
			v.start(t)
			if fresh := post("allocated after repair"); fresh != highest+1 {
				t.Fatal("first allocated video after repair", fresh, highest)
			}
			if s := v.db.video("state", id); s.Live || !s.Archived || s.ArchivedRefs != 3 {
				t.Fatal("archived business rows or references lost", s)
			}
		})
	}
}

type reviewResponse struct {
	raw []byte
	err error
}

func (v *videoRelease) asyncReview(t *testing.T, id int64, remove bool) <-chan reviewResponse {
	t.Helper()
	c := make(chan reviewResponse, 1)
	s := v.s
	method, path := "POST", "/video/pending/approved"
	if remove {
		method, path = "DELETE", "/video/delete"
	}
	go func() {
		_, _, raw, err := s.request(t.Context(), method, path, map[string]int64{"videoId": id}, "reader", nil)
		c <- reviewResponse{raw, err}
	}()
	return c
}
func wireResult(t *testing.T, c <-chan reviewResponse, want bool) wire {
	t.Helper()
	select {
	case r := <-c:
		if r.err != nil {
			t.Fatal(r.err)
		}
		v := value[wire](t, r.raw)
		if string(v["success"]) != fmt.Sprint(want) {
			t.Fatalf("review: %s", r.raw)
		}
		return v
	case <-time.After(8 * time.Second):
		t.Fatal("no HTTP moderation result")
	}
	return nil
}
func (v *videoRelease) review(t *testing.T, id int64, remove, success bool) wire {
	t.Helper()
	return wireResult(t, v.asyncReview(t, id, remove), success)
}
func (v *videoRelease) feedCount(t *testing.T, id int64, want int) {
	t.Helper()
	out := value[wire](t, v.s.call(t, true, "GET", "/feed/getFeedContent?page=1&pageSize=50", nil, "second")["result"])
	items := value[[]wire](t, out["content"])
	n := 0
	for _, row := range items {
		if string(row["videoId"]) == fmt.Sprint(id) {
			n++
		}
	}
	if n != want {
		t.Fatal("feed visibility", id, n, want)
	}
}
func (v *videoRelease) detailAndProgress(t *testing.T, id int64) {
	t.Helper()
	body := map[string]any{"uuid": "reader", "category": "video", "id": fmt.Sprint(id), "anchor": "0:02"}
	v.s.call(t, true, "POST", "/history/merge", body, "reader")
	v.s.call(t, true, "POST", "/video/upvote", map[string]int64{"videoId": id}, "reader")
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := range 8 {
		actor := "reader"
		if i%2 != 0 {
			actor = "second"
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			code, _, raw, e := v.s.request(t.Context(), "GET", fmt.Sprintf("/video?videoId=%d", id), nil, actor, nil)
			var reply struct {
				Success bool
				Video   struct {
					VideoID          int64
					UploaderInfo     struct{ IsSelf, IsFollowing bool }
					VideoUpvoteCount int64
					UserHasUpvoted   bool
				}
			}
			if e == nil && (code != 200 || json.Unmarshal(raw, &reply) != nil || !reply.Success || reply.Video.VideoID != id || reply.Video.VideoUpvoteCount != 1 || reply.Video.UserHasUpvoted != (actor == "reader") || reply.Video.UploaderInfo.IsSelf != (actor == "reader") || reply.Video.UploaderInfo.IsFollowing != (actor == "second")) {
				e = fmt.Errorf("wrong per-viewer detail for %s: %s", actor, raw)
			}
			errs <- e
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if rows := v.db.video("state", id); rows.Watch != 1 || rows.History != 1 || rows.Anchor != `"0:02"` {
		t.Fatal("watch coalescing changed explicit progress", rows)
	}
	v.db.video("revoke", 0)
	stale := value[wire](t, v.s.call(t, true, "GET", fmt.Sprintf("/video?videoId=%d", id), nil, "reader")["video"])
	if _, ok := stale["userHasUpvoted"]; ok {
		t.Fatalf("stale credentials received vote annotations: %s", stale["userHasUpvoted"])
	}
	v.db.video("restore", 0)
	v.s.call(t, true, "POST", "/block/user", map[string]int{"blockUid": 3}, "reader")
	incoming := v.s.call(t, true, "GET", fmt.Sprintf("/video?videoId=%d", id), nil, "second")
	if len(incoming["video"]) == 0 || string(incoming["isBlockedByOther"]) != "true" {
		t.Fatal("incoming block annotation", incoming)
	}
	v.feedCount(t, id, 1)
	v.s.call(t, true, "DELETE", "/block/delete/user", map[string]int{"blockUid": 3}, "reader")
	v.s.call(t, true, "POST", "/block/user", map[string]int{"blockUid": 1}, "second")
	restricted := v.s.call(t, true, "GET", fmt.Sprintf("/video?videoId=%d", id), nil, "second")
	if len(restricted["video"]) != 0 || string(restricted["isBlocked"]) != "true" {
		t.Fatal("viewer block did not restrict video", restricted)
	}
	v.feedCount(t, id, 1)
	v.s.call(t, true, "DELETE", "/block/delete/user", map[string]int{"blockUid": 1}, "second")
	result := v.s.call(t, true, "GET", "/video/search?keyword=Edition", nil, "reader")
	if string(result["videosCount"]) != "1" {
		t.Fatal(result)
	}
}
func (v *videoRelease) staleGeneration(t *testing.T, id int64) {
	t.Helper()
	gate := v.up.arm(t, "before-write", id, 204)
	late := v.asyncReview(t, id, false)
	gate.await(t)
	old := v.db.video("state", id)
	v.up.setFailure(true)
	v.review(t, id, true, false)
	v.up.setFailure(false)
	v.review(t, id, true, true)
	current := v.db.video("state", id)
	if !current.Archived || current.Live || current.Generation <= old.Generation || current.ArchiveActor != 1 || current.Actor != "reader" || current.ArchivedRefs != 3 {
		t.Fatal("deletion did not supersede earlier publish", old, current)
	}
	written := v.up.arm(t, "remote-written", id, 204)
	gate.resume()
	written.await(t)
	if !v.up.has(id) {
		t.Fatal("older projection never overwrote the newly removed remote document")
	}
	v.up.setFailure(true)
	written.resume()
	wireResult(t, late, false)
	v.up.setFailure(false)
	if !v.up.has(id) {
		t.Fatal("unexpected remote cleanup while restoration was unavailable")
	}
	v.recover(t, id, false)
	if s := v.db.video("state", id); s.Generation < current.Generation || s.Live || s.Archives != 1 || !s.Archived {
		t.Fatal("late prior acknowledgement", s)
	}
	v.feedCount(t, id, 0)
	v.checkAudit(t, "video.delete", id, "succeeded")
}
func (v *videoRelease) manualReplay(t *testing.T, id int64) {
	t.Helper()
	v.up.setFailure(true)
	v.review(t, id, false, false)
	v.db.video("expire", id)
	w := v.runWorker(t)
	limit := time.Now().Add(8 * time.Second)
	for v.db.video("state", id).Intent != "manual" {
		if time.Now().After(limit) {
			t.Fatal("worker did not park exhausted work")
		}
		time.Sleep(20 * time.Millisecond)
	}
	w.stop(t, false)
	v.up.setFailure(false)
	out := v.operator(t, "manual", 0)
	if !strings.Contains(string(out["manual"]), fmt.Sprint(id)) {
		t.Fatal(out)
	}
	if st := value[wire](t, v.operator(t, "status", 0)["status"]); value[int64](t, st["manual"]) < 1 {
		t.Fatal(st)
	}
	if replay := v.operator(t, "replay", id); string(replay["replayed"]) != "true" {
		t.Fatal(replay)
	}
	v.recover(t, id, false)
	before := v.db.video("state", id)
	cycled := false
	for range 12 {
		page := value[wire](t, v.operator(t, "inventory", 0)["page"])
		if string(page["cycleComplete"]) == "true" {
			cycled = true
			break
		}
	}
	after := v.db.video("state", id)
	if !cycled || after.InventoryRevision <= before.InventoryRevision {
		t.Fatal("operator inventory did not finish its cycle", before.InventoryRevision, after.InventoryRevision)
	}

}
func (v *videoRelease) videoMaintenance(t *testing.T, archived int64) {
	t.Helper()
	run := func(mode, scope string) maintenanceOutput {
		t.Helper()
		access := v.db.VideoReader
		if mode == "apply" {
			access = v.db.Writer
		}
		env := slices.Clone(access)
		env = append(env, "MAINTENANCE_MODE="+mode)
		if mode == "retention" {
			env = append(env, "MAINTENANCE_REPORT="+scope)
		} else if scope != "" {
			env = append(env, "MAINTENANCE_REPAIR="+scope)
		}

		o, code := startMaintenance(t, v.maintenance, mode, env).wait(t)
		if code != 0 || o.Failure != "" {
			t.Fatal(mode, scope, o.Failure, code)
		}
		return o
	}
	v.db.video("lower-counter", 0)
	if got := run("inspect", ""); len(got.Inspections) == 0 {
		t.Fatal("empty video inspection")
	}
	check := func(mode string, r maintenanceOutput, want string) {
		t.Helper()
		if len(r.Repairs) != 1 || r.Repairs[0].ID != "videos.id" || r.Repairs[0].State != want {
			t.Fatal(mode, r.Repairs)
		}
	}
	check("plan", run("plan", "videos.id"), "pending")
	if s := v.db.video("state", archived); s.Counter != 0 {
		t.Fatal("plan mutated allocator", s)
	}
	check("apply", run("apply", "videos.id"), "applied")
	check("verify", run("verify", "videos.id"), "clean")
	if state := v.db.video("state", archived); state.Counter != archived {
		t.Fatal("allocator ignored highest archived video", state)
	}
	stats := run("retention", "videos")
	for _, row := range stats.Retention {
		if row.View == "retention-videos-archive" && row.Count != 2 {
			t.Fatal("missing archive metadata", row)
		}
	}
	if len(stats.Retention) != 6 {
		t.Fatal(stats.Retention)
	}
	a := run("retention", "assets")
	b := run("retention", "assets")
	stable := func(rows maintenanceOutput) map[string]int64 {
		m := map[string]int64{}
		for _, r := range rows.Retention {
			if r.Class != "oldest-pending-age-seconds" {
				m[r.View+"/"+r.Class] = r.Count
			}
		}
		return m
	}
	if !maps.Equal(stable(a), stable(b)) || len(a.Retention) == 0 {
		t.Fatal("asset inventory changed across read-only runs")
	}
}

func (v *videoRelease) checkAudit(t *testing.T, action string, id int64, outcome string) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	object := audit.Ref("video", fmt.Sprint(id)).String()
	for {
		facts := v.db.invoke(identityAction{Action: "audit", Email: action}).Facts
		for _, f := range facts {
			if f.Object == object && f.Outcome == outcome {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("missing %s audit %s for video %d; %v", action, outcome, id, facts)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
func (v *videoRelease) workerLease(t *testing.T, id int64) {
	t.Helper()
	v.up.setFailure(true)
	v.review(t, id, false, false)
	v.up.setFailure(false)
	v.db.video("expire", id)
	first := v.up.arm(t, "remote-written", id, 204)
	worker := v.runWorker(t)
	first.await(t)
	current := v.db.video("state", id)
	status := value[wire](t, v.operator(t, "status", 0)["status"])
	if current.Intent != "running" || current.Attempts != 1 || value[int64](t, status["running"]) < 1 {
		t.Fatal("worker claim was not persisted", current, status)
	}
	worker.stop(t, true)
	first.resume()
	second := v.up.arm(t, "remote-written", id, 204)
	successor := v.runWorker(t)
	select {
	case <-second.reached:
		t.Fatal("successor stole an active worker lease")
	case <-time.After(100 * time.Millisecond):
	}
	v.db.video("expire", id)
	second.await(t)
	renewed := v.db.video("state", id)
	if renewed.Intent != "running" || renewed.Generation != current.Generation || renewed.Attempts != 2 {
		t.Fatal("wrong reclaimed lease", current, renewed)
	}
	second.resume()
	end := time.Now().Add(6 * time.Second)
	for {
		state := v.db.video("state", id)
		if state.Intent == "clean" && state.Pending && !v.up.has(id) {
			break
		}
		if time.Now().After(end) {
			t.Fatal("reclaimed work did not settle", state)
		}
		time.Sleep(20 * time.Millisecond)
	}
	successor.stop(t, false)
}
