package editions_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/reina0721/dokidoki/backend/tests/support/siteprocess"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// The independent protocol peer persists receipts, documents and an FTS index
// in one database. The application sees only authenticated HTTP operations.
type searchGateway struct {
	db                         *sql.DB
	server                     *httptest.Server
	hold, partial, partialRead atomic.Bool
	waiting                    chan struct{}
}

func newSearchGateway(t *testing.T) *searchGateway {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "gateway.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	for _, ddl := range []string{"CREATE TABLE documents(id INTEGER PRIMARY KEY,body TEXT NOT NULL)", "CREATE VIRTUAL TABLE terms USING fts5(content)", "CREATE TABLE changes(serial INTEGER PRIMARY KEY,id INTEGER NOT NULL,op TEXT NOT NULL,body TEXT,state TEXT NOT NULL)"} {
		if _, err = db.Exec(ddl); err != nil {
			t.Fatal(err)
		}
	}
	g := &searchGateway{db: db, waiting: make(chan struct{}, 1)}
	g.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := g.handle(w, r); err != nil {
			http.Error(w, "gateway operation failed", 503)
		}
	}))
	t.Cleanup(g.server.Close)
	return g
}
func (g *searchGateway) env() []string {
	return []string{"VIDEO_SEARCH_ENDPOINTS=" + g.server.URL, "VIDEO_SEARCH_TARGET=films", "VIDEO_SEARCH_READ_USER=reader", "VIDEO_SEARCH_READ_PASSWORD=read-key", "VIDEO_SEARCH_WRITE_USER=writer", "VIDEO_SEARCH_WRITE_PASSWORD=write-key"}
}
func (g *searchGateway) handle(w http.ResponseWriter, r *http.Request) error {
	rest, ok := strings.CutPrefix(r.URL.Path, "/v1/targets/films/")
	if !ok {
		http.NotFound(w, r)
		return nil
	}
	u, p, ok := r.BasicAuth()
	read := r.Method == "POST" && rest == "candidates"
	if !ok || read && (u != "reader" || p != "read-key") || !read && (u != "writer" || p != "write-key") {
		w.WriteHeader(403)
		return nil
	}
	ctx := r.Context()
	if read {
		var q struct{ Keyword string }
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			return err
		}
		rows, err := g.db.QueryContext(ctx, "SELECT rowid FROM terms WHERE terms MATCH ? ORDER BY bm25(terms),rowid LIMIT 10", `"`+strings.ReplaceAll(q.Keyword, `"`, `""`)+`"`)
		if err != nil {
			return err
		}
		defer rows.Close()
		ids := []int64{}
		for rows.Next() {
			var id int64
			if err = rows.Scan(&id); err != nil {
				return err
			}
			ids = append(ids, id)
		}
		if err = rows.Err(); err != nil {
			return err
		}
		return json.NewEncoder(w).Encode(map[string]any{"ids": ids, "complete": !g.partialRead.Load()})
	}
	tx, err := g.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id, receipt int64
	var op, state string
	var body string
	switch {
	case strings.HasPrefix(rest, "videos/") && (r.Method == "PUT" || r.Method == "DELETE"):
		id, err = strconv.ParseInt(strings.TrimPrefix(rest, "videos/"), 10, 64)
		if err != nil || id < 1 {
			return errors.New("invalid ID")
		}
		op = "delete"
		if r.Method == "PUT" {
			op = "publish"
			var raw json.RawMessage
			if err = json.NewDecoder(r.Body).Decode(&raw); err != nil {
				return err
			}
			body = string(raw)
		}
		res, err := tx.ExecContext(ctx, "INSERT INTO changes(id,op,body,state) VALUES(?,?,?,'pending')", id, op, body)
		if err != nil {
			return err
		}
		receipt, err = res.LastInsertId()
		if err != nil {
			return err
		}
		state = "pending"
	case strings.HasPrefix(rest, "changes/") && r.Method == "GET":
		receipt, err = strconv.ParseInt(strings.TrimPrefix(rest, "changes/"), 10, 64)
		if err != nil {
			return err
		}
		if err = tx.QueryRowContext(ctx, "SELECT id,op,body,state FROM changes WHERE serial=?", receipt).Scan(&id, &op, &body, &state); err != nil {
			return err
		}
		if state == "pending" {
			if g.hold.Load() {
				select {
				case g.waiting <- struct{}{}:
				default:
				}
			} else if !g.partial.Load() {
				var latest int64
				if err = tx.QueryRowContext(ctx, "SELECT max(serial) FROM changes WHERE id=?", id).Scan(&latest); err != nil {
					return err
				}
				state = "superseded"
				if latest == receipt {
					if _, err = tx.ExecContext(ctx, "DELETE FROM terms WHERE rowid=?", id); err != nil {
						return err
					}
					if op == "delete" {
						_, err = tx.ExecContext(ctx, "DELETE FROM documents WHERE id=?", id)
					} else {
						_, err = tx.ExecContext(ctx, "INSERT INTO documents(id,body) VALUES(?,?) ON CONFLICT(id) DO UPDATE SET body=excluded.body", id, body)
						if err == nil {
							_, err = tx.ExecContext(ctx, "INSERT INTO terms(rowid,content) SELECT id,coalesce(json_extract(body,'$.title'),'')||' '||coalesce(json_extract(body,'$.description'),'') FROM documents WHERE id=?", id)
						}
					}
					if err != nil {
						return err
					}
					state = "visible"
				}
				if _, err = tx.ExecContext(ctx, "UPDATE changes SET state=? WHERE serial=?", state, receipt); err != nil {
					return err
				}
			}
		}
	default:
		http.NotFound(w, r)
		return nil
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if state == "pending" {
		w.WriteHeader(202)
	}
	return json.NewEncoder(w).Encode(map[string]any{"id": id, "state": state, "operation": op, "receipt": strconv.FormatInt(receipt, 10), "partial": g.partial.Load()})
}
func TestAlternativeVideoSearch(t *testing.T) {
	bin := buildProductCommand(t, "sqlite", "server", "serverfull", []string{"extensions/integrations/videosearchhttp"}, func(t *testing.T, dir string) {
		replaceProductProvider(t, dir, "integrations.video-search.index", "integrations.video-search-http.index")
	})
	checkSearchReplacement(t, bin)
}
func checkSearchReplacement(t *testing.T, bin string) {
	t.Helper()
	g := newSearchGateway(t)
	db := identityStorage(t, "sqlite")
	env := slices.Concat(db.Writer, db.Audit, g.env(), []string{"CORS_ALLOWED_ORIGINS=https://community.example", "ADMISSION_ALLOWED_ORIGINS=https://community.example", "ADMISSION_ENFORCE_ORIGIN=guarded", "AUDIT_JOURNAL_PATH=" + filepath.Join(testcheckout.PrivateDir(t), "audit.db"), "AUDIT_RETENTION_DAYS=30", "AUDIT_DESTINATION_ID=search-replacement"})
	c, url, _ := siteprocess.StartWithReadiness(t, bin, t.TempDir(), env, 200)
	s := librarySite{c, url}
	db.seedVideo(t)
	create := func(title string) int64 {
		t.Helper()
		result := s.call(t, true, "POST", "/video/upload", map[string]any{"title": title, "videoPart": []any{map[string]any{"id": 0, "videoPartTitle": "part", "link": "historical-part"}}, "image": "historical-cover", "uploaderId": 1, "duration": 3, "videoCategory": "music", "copyright": "original", "originalAuthor": "Author", "originalLink": "source", "pushToFeed": true, "ensureOriginal": true, "videoTagList": []any{}}, "reader")
		return value[int64](t, result["videoId"])
	}
	id := create("Aurora sonata")
	release := videoRelease{s: s}
	g.partial.Store(true)
	release.review(t, id, false, false)
	if x := db.video("state", id); !x.Pending || x.Generation == 0 {
		t.Fatal("partial submission published video", x)
	}
	g.partial.Store(false)
	g.hold.Store(true)
	done := release.asyncReview(t, id, false)
	select {
	case <-g.waiting:
	case <-time.After(4 * time.Second):
		t.Fatal("application did not wait for the change receipt")
	}
	if x := db.video("state", id); !x.Pending {
		t.Fatal("video published before the index was visible")
	}
	assertCandidates := func(want int) {
		t.Helper()
		out := s.call(t, true, "GET", "/video/search?keyword=aurora", nil, "reader")
		if value[int](t, out["videosCount"]) != want {
			t.Fatal("wrong candidate count", out)
		}
		if want == 1 {
			rows := value[[]wire](t, out["videos"])
			if len(rows) != 1 || value[int64](t, rows[0]["videoId"]) != id {
				t.Fatal(rows)
			}
		}
	}
	assertCandidates(0)
	g.hold.Store(false)
	wireResult(t, done, true)
	assertCandidates(1)
	var observed string
	if err := g.db.QueryRow("SELECT body FROM documents WHERE id=?", id).Scan(&observed); err != nil {
		t.Fatal(err)
	}
	fields := value[wire](t, []byte(observed))
	if string(fields["title"]) != `"Aurora sonata"` || string(fields["category"]) != `"music"` || len(fields["kvid"]) != 0 {
		t.Fatal("gateway projection", fields)
	}
	g.partialRead.Store(true)
	s.call(t, false, "GET", "/video/search?keyword=aurora", nil, "reader")
	g.partialRead.Store(false)
	g.partial.Store(true)
	release.review(t, id, true, false)
	if x := db.video("state", id); !x.Live || x.Pending || x.Archived {
		t.Fatal("partial remote delete committed", x)
	}
	g.partial.Store(false)
	release.review(t, id, true, true)
	assertCandidates(0)
	if x := db.video("state", id); x.Live || !x.Archived {
		t.Fatal("visible deletion", x)
	}
	// The consumer deadline also cancels receipt polling. No acknowledgeable
	// document exists at the data endpoint while the receipt remains pending.
	another := create("Deadline example")
	g.hold.Store(true)
	ctx, cancel := context.WithTimeout(t.Context(), 750*time.Millisecond)
	defer cancel()
	_, _, _, err := s.request(ctx, "POST", "/video/pending/approved", map[string]int64{"videoId": another}, "reader", nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("pending request ignored cancellation", err)
	}
	var count int
	if err = g.db.QueryRow("SELECT count(*) FROM documents WHERE id=?", another).Scan(&count); err != nil || count != 0 {
		t.Fatal("unconfirmed document appeared", count, err)
	}
	// The caller can leave before the server finishes its detached reconciliation.
	// Wait for its DELETE and visibility acknowledgement before issuing a new
	// approval. The next generation must not race a late repair of the old one.
	waitForRecovery := func(state string) {
		t.Helper()
		deadline := time.Now().Add(4 * time.Second)
		for {
			var seen bool
			err := g.db.QueryRow("SELECT EXISTS(SELECT 1 FROM changes WHERE id=? AND op='delete' AND state=?)", another, state).Scan(&seen)
			if err != nil {
				t.Fatal(err)
			}
			if seen {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("cancelled approval did not reconcile video %d to %s", another, state)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	waitForRecovery("pending")
	g.hold.Store(false)
	waitForRecovery("visible")
	release.review(t, another, false, true)
	// Equal scores use stable logical IDs. Punctuation reaches the peer
	// as ordinary input and the public response retains the candidate order.
	first := create("Coda: Alpha")
	second := create("Coda: Alpha")
	release.review(t, second, false, true)
	release.review(t, first, false, true)
	rows := value[[]wire](t, s.call(t, true, "GET", "/video/search?keyword=Coda%3A+Alpha", nil, "reader")["videos"])
	if len(rows) != 2 || value[int64](t, rows[0]["videoId"]) != first || value[int64](t, rows[1]["videoId"]) != second {
		t.Fatal("tied candidate order", rows)
	}
	empty := s.call(t, false, "GET", "/video/search?keyword=", nil, "reader")
	if value[string](t, empty["message"]) != "使用关键字搜索视频失败，必要参数为空" {
		t.Fatal(empty)
	}
	// A stale index document for a pending video and a published video whose
	// historical author no longer exists must both disappear on rehydration.
	pending := create("Withheld")
	if _, err = g.db.Exec("INSERT INTO terms(rowid,content) VALUES(?,?)", pending, "Withheld"); err != nil {
		t.Fatal(err)
	}
	appDB, err := sql.Open("sqlite", strings.TrimPrefix(db.Writer[0], "SQLITE_PATH="))
	if err != nil {
		t.Fatal(err)
	}
	defer appDB.Close()
	result, err := appDB.Exec("UPDATE videos SET uploader_uuid='historical-missing',doc_json=json_set(doc_json,'$.uploaderUUID','historical-missing') WHERE kvid=?", another)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	for _, keyword := range []string{"Withheld", "Deadline"} {
		out := s.call(t, true, "GET", "/video/search?keyword="+keyword, nil, "reader")
		if value[int](t, out["videosCount"]) != 0 || value[string](t, out["message"]) != "使用关键字搜索视频成功，但没有已公开的视频" {
			t.Fatal(keyword, out)
		}
	}
	t.Logf("replacement search acknowledged visible publication and removal for logical KVID %s", fmt.Sprint(id))
}
