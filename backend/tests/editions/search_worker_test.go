package editions_test

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tools/edition/selection"
)

// Select the same reviewed worker profile and single replacement as tools/edition.
func selectSearchWorker(t *testing.T, dir string) []byte {
	t.Helper()
	base := filepath.Join(dir, "extensions", "catalog", "videoindexworker")
	raw, err := os.ReadFile(filepath.Join(base, "relational.profile.json"))
	if err != nil {
		t.Fatal(err)
	}
	var profile editionSelection
	if err = json.Unmarshal(raw, &profile); err != nil {
		t.Fatal(err)
	}
	changes, err := selection.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	selected, err := changes["search"].Apply(&profile)
	if err != nil || !selected || profile.ID != "videoindexworker" {
		t.Fatal("worker does not select the reviewed search provider", err)
	}
	raw, err = json.MarshalIndent(profile, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	raw = append(raw, '\n')
	if err = os.WriteFile(filepath.Join(base, "profile.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestAlternativeSearchWorkerAcknowledgesRecovery(t *testing.T) {
	bin := buildProductCommand(t, "sqlite", "video-index-worker", "videoindexworker", []string{"extensions/integrations/videosearchhttp"}, func(t *testing.T, dir string) { selectSearchWorker(t, dir) })
	checkSearchWorker(t, bin)
}

type searchWorkerReceipt struct {
	Video, Generation, Receipt int64
	State, Operation, Term     string
}

func checkSearchWorker(t *testing.T, binary string) searchWorkerReceipt {
	t.Helper()
	const id, generation int64 = 77, 17
	const title = "Borealis recovery"
	peer := newSearchGateway(t)
	peer.hold.Store(true)
	file := filepath.Join(t.TempDir(), "worker.sqlite")
	v := videoRelease{worker: binary, env: slices.Concat(peer.env(), []string{"SQLITE_PATH=" + file, "SQLITE_MODE=writer", "VIDEO_INDEX_REPAIR_POLL=15ms", "VIDEO_INDEX_REPAIR_INVENTORY_INTERVAL=10m"})}
	w := v.runWorker(t)
	db, err := sql.Open("sqlite", file+"?_pragma=busy_timeout(3000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	checkRunning := func() {
		t.Helper()
		select {
		case <-w.done:
			t.Fatalf("worker stopped: %v %s", w.exit, w.out.String())
		default:
		}
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		checkRunning()
		var ready bool
		err = db.QueryRow("SELECT count(*)=3 FROM sqlite_schema WHERE name IN('videos','video_versions','video_index_repairs')").Scan(&ready)
		if err != nil {
			t.Fatal(err)
		}
		if ready {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("worker did not prepare its schema")
		}
		time.Sleep(10 * time.Millisecond)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`INSERT INTO videos(kvid,uploader_uuid,pending_review,compat_ordinal,doc_json)
		VALUES(?,'worker-author',0,?,json_object('videoId',?,'title',?,'description','fixture','videoCategory','music','videoTagList',json('[]')))`, id, id, id, title); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec("INSERT INTO video_index_repairs(kvid,generation,state,due_ms,waiting_ms) VALUES(?,?,'waiting',0,0)", id, generation); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-peer.waiting:
	case <-w.done:
		t.Fatalf("worker stopped without requesting visibility: %v %s", w.exit, w.out.String())
	case <-time.After(15 * time.Second):
		t.Fatal("worker did not reach the FTS receipt")
	}
	var state string
	var gen int64
	readLocal := func() {
		t.Helper()
		if err = db.QueryRow("SELECT generation,state FROM video_index_repairs WHERE kvid=?", id).Scan(&gen, &state); err != nil {
			t.Fatal(err)
		}
	}
	readLocal()
	if gen != generation || state != "running" {
		t.Fatalf("premature local completion: %d %s", gen, state)
	}
	var receipt int64
	if err = peer.db.QueryRow("SELECT serial FROM changes WHERE id=? AND op='publish' AND state='pending'", id).Scan(&receipt); err != nil {
		t.Fatal(err)
	}
	peer.hold.Store(false)
	deadline = time.Now().Add(15 * time.Second)
	for {
		checkRunning()
		readLocal()
		if state == "clean" && gen == generation {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("visible projection did not clear generation: %d %s", gen, state)
		}
		time.Sleep(10 * time.Millisecond)
	}
	var visible bool
	if err = peer.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM changes c JOIN documents d ON d.id=c.id JOIN terms ON terms.rowid=d.id
		WHERE c.serial=? AND c.id=? AND c.state='visible' AND c.op='publish' AND json_extract(d.body,'$.title')=? AND terms MATCH 'Borealis')`, receipt, id, title).Scan(&visible); err != nil || !visible {
		t.Fatal("persisted FTS projection or matching acknowledgement missing", err)
	}
	w.stop(t, false)
	return searchWorkerReceipt{id, gen, receipt, state, "publish", "Borealis"}
}
