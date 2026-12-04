package editions_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/tests/editions/testdata/libraryfacts"
	"github.com/reina0721/dokidoki/backend/tests/support/siteprocess"
)

type librarySite struct {
	*http.Client
	url string
}

func (s librarySite) request(ctx context.Context, method, path string, body any, actor string, headers http.Header) (int, http.Header, []byte, error) {
	var input []byte
	var err error
	if body != nil {
		input, err = json.Marshal(body)
		if err != nil {
			return 0, nil, nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, s.url+path, bytes.NewReader(input))
	if err != nil {
		return 0, nil, nil, err
	}
	req.Header.Set("Origin", "https://community.example")
	req.Header.Set("Content-Type", "application/json")
	if actor != "" {
		uid := map[string]string{"reader": "1", "orphan": "2", "second": "3", "guest": "4"}[actor]
		req.Header.Set("Cookie", "uid="+uid+"; uuid="+actor+"; token=session-"+actor+"; user-data-bootstrap-hint=hint-"+actor)
	}
	for k, vs := range headers {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	res, err := s.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	return res.StatusCode, res.Header, raw, err
}

type wire map[string]json.RawMessage

func (s librarySite) call(t *testing.T, success bool, method, path string, body any, actor string) wire {
	t.Helper()
	code, h, raw, err := s.request(t.Context(), method, path, body, actor, nil)
	var reply wire
	if err != nil || code != 200 || !strings.HasPrefix(h.Get("Content-Type"), "application/json") || json.Unmarshal(raw, &reply) != nil || string(reply["success"]) != fmt.Sprint(success) {
		t.Fatalf("%s %s: HTTP %d %s %v", method, path, code, raw, err)
	}
	return reply
}
func value[T any](t *testing.T, raw json.RawMessage) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("invalid response %s: %v", raw, err)
	}
	return v
}
func TestLibraryServerEditions(t *testing.T) {
	for _, edition := range []string{"mongo", "sqlite"} {
		t.Run(edition, func(t *testing.T) {
			bin := buildEditionCommand(t, edition, "server", "serverfull", filepath.Join("testdata", edition, "library-server.json"), []string{"extensions/domains/video/votes/adapters/" + edition, "extensions/domains/video/comments/adapters/" + edition, "extensions/domains/library/history/adapters/" + edition})
			db := identityStorage(t, edition)
			peer := newLibraryMediaPeer(t)
			env := slices.Concat(db.Writer, peer.env(), []string{"CORS_ALLOWED_ORIGINS=https://community.example", "ADMISSION_ALLOWED_ORIGINS=https://community.example", "ADMISSION_ENFORCE_ORIGIN=guarded"})
			start := func() (librarySite, func()) {
				c, u, stop := siteprocess.StartWithReadiness(t, bin, t.TempDir(), env, 200)
				return librarySite{c, u}, stop
			}
			s, stop := start()
			db.group("seed", "")
			db.library("seed")
			avatar := libraryMedia(t, s, db, peer).Avatar
			historyID, tagID := libraryCollections(t, s)
			libraryVotes(t, s, db)
			libraryDiscussion(t, s, db)
			before := db.library("state")
			if before.Avatar != avatar || before.Asset != media.Fingerprint(avatar) || before.Reservations != 4 || before.References != 2 || before.Favorites != 1 || before.Tags != 2 || before.Histories != 1 || before.HistoryID != historyID || before.Anchor != `"0:05"` || before.Danmaku != 1 || before.Comments != 1 || before.Removed != 1 || before.Floors != 2 || before.Ballots != 1 {
				t.Fatalf("unexpected independent outcome %+v", before)
			}
			stop()
			fresh, stop := start()
			defer stop()
			if rows := value[[]wire](t, fresh.call(t, true, "GET", "/history/filter?videoTitle=%5Etitle9", nil, "reader")["result"]); len(rows) != 1 || string(rows[0]["anchor"]) != `"0:05"` || string(rows[0]["uploader"]) != `"second"` || string(rows[0]["id"]) != "9" {
				t.Fatal("stored progress response", rows)
			}
			if rows := value[[]wire](t, fresh.call(t, true, "GET", "/favorites", nil, "reader")["result"]); len(rows) != 1 || string(rows[0]["favoritesTitle"]) != `"shelf"` {
				t.Fatal("stored favorites", rows)
			}
			tags := value[[]wire](t, fresh.call(t, true, "POST", "/video/tag/get", map[string]any{"tagId": []int64{tagID}}, "")["result"])
			if len(tags) != 1 || string(tags[0]["tagId"]) != fmt.Sprint(tagID) {
				t.Fatal(tags)
			}
			cs := fresh.call(t, true, "GET", "/video/comment?videoId=9&page=1", nil, "reader")
			if string(cs["videoCommentCount"]) != "1" || string(value[[]wire](t, cs["videoCommentList"])[0]["commentRoute"]) != `"9.2"` {
				t.Fatal(cs)
			}
			if got := value[[]wire](t, fresh.call(t, true, "GET", "/video/danmaku?videoId=9", nil, "")["danmaku"]); len(got) != 1 || string(got[0]["text"]) != `"moving"` {
				t.Fatal(got)
			}
			checkLibraryInventory(t, edition, db.Writer)
			after := db.library("state")
			if !reflect.DeepEqual(before, after) {
				t.Fatal("durability", before, after)
			}
		})
	}
}
func libraryCollections(t *testing.T, s librarySite) (string, int64) {
	t.Helper()
	fav := value[wire](t, s.call(t, true, "POST", "/favorites/create", map[string]any{"favoritesTitle": "shelf", "favoritesBio": "my bio"}, "reader")["result"])
	if string(fav["creator"]) != "1" || string(fav["editor"]) != "[]" {
		t.Fatal(fav)
	}
	if got := value[[]wire](t, s.call(t, true, "GET", "/favorites", nil, "second")["result"]); len(got) != 0 {
		t.Fatal("another user's favorites", got)
	}
	merge := map[string]any{"uuid": "reader", "category": "video", "id": "9", "anchor": "0:15"}
	first := value[wire](t, s.call(t, true, "POST", "/history/merge", merge, "reader")["result"])
	delete(merge, "anchor")
	without := value[wire](t, s.call(t, true, "POST", "/history/merge", merge, "reader")["result"])
	merge["anchor"] = "0:05"
	last := value[wire](t, s.call(t, true, "POST", "/history/merge", merge, "reader")["result"])
	if string(first["anchor"]) != `"0:15"` || string(without["anchor"]) != "null" || string(last["anchor"]) != `"0:05"` || string(first["_id"]) != string(last["_id"]) {
		t.Fatal("manual progress overwrites", first, without, last)
	}
	tag := map[string]any{"tagNameList": []any{map[string]any{"lang": "en", "tagName": []any{map[string]any{"name": "LibraryTopic", "isDefault": true, "isOriginalTagName": false}}}}}
	created := value[wire](t, s.call(t, true, "POST", "/video/tag/create", tag, "reader")["result"])
	s.call(t, false, "POST", "/video/tag/create", tag, "reader")
	tags := value[[]wire](t, s.call(t, true, "GET", "/video/tag/search?tagName=%5Elibrarytopic", nil, "")["result"])
	if len(tags) != 1 || string(tags[0]["tagId"]) != string(created["tagId"]) {
		t.Fatal("tag search", tags, created)
	}
	return value[string](t, first["_id"]), value[int64](t, created["tagId"])
}
func libraryVotes(t *testing.T, s librarySite, db identityDatabase) {
	t.Helper()
	body := map[string]int{"videoId": 9}
	dup := s.call(t, false, "POST", "/video/upvote", body, "reader")
	if string(dup["message"]) != `"视频点赞失败，用户已点赞"` {
		t.Fatal(dup)
	}
	get := func(rows []libraryfacts.Vote, uuid string, down bool) libraryfacts.Vote {
		t.Helper()
		for _, v := range rows {
			if v.UUID == uuid && v.Video == 9 && v.Down == down {
				return v
			}
		}
		t.Fatal("missing expected vote", uuid, down)
		return libraryfacts.Vote{}
	}
	rows := db.library("state").Votes
	if v := get(rows, "reader", false); v.Voted != 21 || v.Edited != 21 || v.Invalid {
		t.Fatal("legacy UID merge", v)
	}
	if v := get(rows, "foreign", false); v.Voted != 14 || v.Invalid {
		t.Fatal("foreign UUID", v)
	}
	if r := s.call(t, true, "POST", "/video/downvote", body, "reader"); string(r["videoDownvoteCount"]) != "1" {
		t.Fatal(r)
	}
	if r := s.call(t, true, "DELETE", "/video/downvote/cancel", body, "reader"); string(r["videoDownvoteCount"]) != "0" {
		t.Fatal(r)
	}
	s.call(t, false, "DELETE", "/video/downvote/cancel", body, "reader")
	rows = db.library("state").Votes
	if a, b := get(rows, "reader", false), get(rows, "reader", true); !a.Invalid || !b.Invalid || a.Voted != 21 || a.Edited <= 21 || b.Voted <= 21 {
		t.Fatal("persistent retired rows", a, b)
	}
	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make(chan error, 8)
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			direction := "upvote"
			label := "点赞"
			if i%2 != 0 {
				direction = "downvote"
				label = "点踩"
			}
			code, _, raw, e := s.request(t.Context(), "POST", "/video/"+direction, map[string]int{"videoId": 42}, "reader", nil)
			var reply struct {
				Success bool
				Message string
			}
			if e == nil && (code != 200 || json.Unmarshal(raw, &reply) != nil || !reply.Success && reply.Message != "视频"+label+"失败，用户已"+label) {
				e = fmt.Errorf("concurrent vote HTTP %d %s", code, raw)
			}
			errs <- e
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	var n, active int
	for _, v := range db.library("state").Votes {
		if v.Video == 42 {
			n++
			if !v.Invalid {
				active++
			}
		}
	}
	if n != 2 || active != 1 {
		t.Fatal("opposite direction histories", n, active)
	}
}
func libraryDiscussion(t *testing.T, s librarySite, db identityDatabase) {
	t.Helper()
	post := func(actor, text string, ok bool) wire {
		return s.call(t, ok, "POST", "/video/comment/emit", map[string]any{"videoId": 9, "text": text}, actor)
	}
	if r := post("orphan", "no profile", false); string(r["message"]) != `"视频评论发送成功，请尝试刷新页面"` {
		t.Fatal(r)
	}
	if r := db.library("state"); r.Comments != 0 || r.Floors != 0 {
		t.Fatal("rolled-back comment", r)
	}
	c := value[wire](t, post("reader", "top", true)["videoComment"])
	if string(c["commentRoute"]) != `"9.1"` {
		t.Fatal(c)
	}
	id := value[string](t, c["_id"])
	vote := map[string]any{"videoId": 9, "id": id}
	s.call(t, true, "POST", "/video/comment/upvote", vote, "reader")
	s.call(t, true, "DELETE", "/video/comment/upvote/cancel", vote, "reader")
	db.library("clear-floor")
	c2 := value[wire](t, post("second", "second", true)["videoComment"])
	if string(c2["commentRoute"]) != `"9.2"` {
		t.Fatal("floor recovered from documents", c2)
	}
	s.call(t, true, "DELETE", "/video/comment/deleteSelfComment", map[string]any{"videoId": 9, "commentRoute": "9.1"}, "reader")
	s.call(t, true, "POST", "/video/danmaku/emit", map[string]any{"videoId": 9, "time": 1.25, "text": "moving", "color": "Aa09", "fontSize": "small", "mode": "rtl", "enableRainbow": false}, "second")
	s.call(t, true, "POST", "/block/user", map[string]any{"blockUid": 1}, "second")
	for _, tc := range []struct{ path, field string }{{"/video/comment?videoId=9&page=1", "videoCommentList"}, {"/video/danmaku?videoId=9", "danmaku"}} {
		rows := value[[]wire](t, s.call(t, true, "GET", tc.path, nil, "reader")[tc.field])
		if len(rows) != 1 || string(rows[0]["isBlockedByOther"]) != "true" {
			t.Fatalf("incoming block %s %v", tc.path, rows)
		}
	}
}
