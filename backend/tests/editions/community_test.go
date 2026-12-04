package editions_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/tests/support/siteprocess"
)

type communityReply struct {
	Success        bool
	Message        string
	Result         json.RawMessage
	Lonely         json.RawMessage `json:"isLonely"`
	TotalCount     *int64
	BlocklistCount *int64
	Overload       bool            `json:"isOverload"`
	Group          json.RawMessage `json:"feedGroupResult"`
}
type communitySite struct {
	client *http.Client
	url    string
}

func (c communitySite) send(ctx context.Context, method, path string, payload any, actor string) (reply communityReply, err error) {
	var body string
	if payload != nil {
		data, e := json.Marshal(payload)
		if e != nil {
			return reply, e
		}
		body = string(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.url+path, strings.NewReader(body))
	if err != nil {
		return reply, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://community.example")
	if actor != "" {
		uid := map[string]string{"reader": "1", "orphan": "2", "second": "3", "guest": "4"}[actor]
		req.Header.Set("Cookie", "uid="+uid+"; uuid="+actor+"; token=session-"+actor)
	}
	response, err := c.client.Do(req)
	if err != nil {
		return reply, err
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return reply, fmt.Errorf("HTTP status %d", response.StatusCode)
	}
	err = json.NewDecoder(response.Body).Decode(&reply)
	return
}
func (c communitySite) call(t *testing.T, ok bool, method, path string, payload any, actor string) communityReply {
	t.Helper()
	reply, err := c.send(t.Context(), method, path, payload, actor)
	if err != nil || reply.Success != ok {
		t.Fatalf("%s %s: success=%t, message=%q, %v", method, path, reply.Success, reply.Message, err)
	}
	return reply
}

type groupProjection struct {
	ID      json.RawMessage `json:"_id"`
	UUID    string          `json:"feedGroupUuid"`
	Name    string          `json:"feedGroupName"`
	Owner   string          `json:"feedGroupCreatorUuid"`
	Cover   string          `json:"customCover"`
	Members []string        `json:"uuidList"`
}

func groupRow(t *testing.T, raw json.RawMessage) groupProjection {
	t.Helper()
	var g groupProjection
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	return g
}
func (c communitySite) groups(t *testing.T, actor string) []groupProjection {
	t.Helper()
	r := c.call(t, true, "GET", "/feed/getFeedGroupList", nil, actor)
	var rows []groupProjection
	if err := json.Unmarshal(r.Result, &rows); err != nil || rows == nil {
		t.Fatal("group list", err)
	}
	return rows
}
func (c communitySite) feed(t *testing.T, page, size int, group, lonely string, count int, ids ...int) {
	t.Helper()
	path := fmt.Sprintf("/feed/getFeedContent?page=%d&pageSize=%d", page, size)
	if group != "" {
		path += "&feedGroupUuid=" + group
	}
	reply := c.call(t, true, "GET", path, nil, "reader")
	if string(reply.Lonely) != lonely {
		t.Fatalf("wrong feed loneliness: %s", reply.Lonely)
	}
	var result struct {
		Count   int
		Content []map[string]json.RawMessage
	}
	if err := json.Unmarshal(reply.Result, &result); err != nil || result.Count != count || result.Content == nil || len(result.Content) != len(ids) {
		t.Fatalf("feed page %d/%d expected %d selected and %v cards, received %s", page, size, count, ids, reply.Result)
	}
	for i, row := range result.Content {
		id := ids[i]
		expected := map[string]string{"_id": fmt.Sprintf("%q", fmt.Sprint("v", id)), "videoId": fmt.Sprint(id), "title": fmt.Sprintf("%q", fmt.Sprint("title", id)), "uploadDate": "7", "uploader": `"second"`}
		if len(row) != len(expected) {
			t.Fatalf("feed leaked or omitted card fields: %s", reply.Result)
		}
		for k, v := range expected {
			if string(row[k]) != v {
				t.Fatalf("wrong %s for feed card %d: %s", k, id, row[k])
			}
		}
	}
}
func verifyCommunity(t *testing.T, edition string) {
	server := buildEditionCommand(t, edition, "server", "serverfull", filepath.Join("testdata", edition, "community-server.json"), []string{"extensions/domains/community/feed/adapters/" + edition, "extensions/domains/community/feedgroups/adapters/" + edition, "extensions/domains/community/relationships/adapters/" + edition, "extensions/domains/community/blocking/adapters/" + edition})
	db := identityStorage(t, edition)
	var signed atomic.Int32
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer remote-token" || r.ParseMultipartForm(4096) != nil || !strings.HasPrefix(r.FormValue("id"), "feed-group-cover-reader-") {
			t.Error("unexpected group cover signing request")
			w.WriteHeader(400)
			return
		}
		signed.Add(1)
		fmt.Fprint(w, `{"success":true,"result":{"uploadURL":"https://upload.example.test/once"}}`)
	}))
	t.Cleanup(remote.Close)
	env := append(slices.Clone(db.Writer), "CF_IMAGES_ENDPOINT_URL="+remote.URL, "CF_IMAGES_TOKEN=remote-token", "CORS_ALLOWED_ORIGINS=https://community.example", "ADMISSION_ALLOWED_ORIGINS=https://community.example", "ADMISSION_ENFORCE_ORIGIN=guarded")
	start := func() (communitySite, func()) {
		c, url, stop := siteprocess.StartWithReadiness(t, server, t.TempDir(), env, 200)
		return communitySite{c, url}, stop
	}
	s, stop := start()
	db.group("seed", "")
	s.feed(t, 1, 3, "", `{"noFollowing":true}`, 0)
	s.feed(t, 0, 3, "", `{"noFollowing":true}`, 0)
	s.call(t, false, "GET", "/feed/getFeedContent?page=-2", nil, "reader")
	s.call(t, true, "POST", "/feed/following", map[string]int{"followingUid": 2}, "reader")
	s.feed(t, 1, 1, "", "false", 1)
	s.call(t, true, "POST", "/feed/following", map[string]int{"followingUid": 3}, "reader")
	s.call(t, false, "POST", "/feed/following", map[string]int{"followingUid": 3}, "reader")
	s.feed(t, 1, 1, "", "false", 2)
	s.feed(t, 2, 1, "", "false", 2, 9)
	s.feed(t, 3, 1, "", "false", 2)
	edges := s.call(t, true, "GET", "/feed/following/list?targetUid=1&page=1&pageSize=10", nil, "reader")
	if edges.TotalCount == nil || *edges.TotalCount != 2 {
		t.Fatal("relationship page count", string(edges.Result))
	}
	db.group("private", "")
	s.call(t, false, "GET", "/feed/following/list?targetUid=1&page=1", nil, "guest")
	s.call(t, true, "GET", "/feed/following/list?targetUid=1&page=1", nil, "reader")
	for _, change := range []struct {
		actor, kind, key string
		v                any
	}{{"reader", "hideuser", "hideUid", 3}, {"second", "user", "blockUid", 1}, {"reader", "keyword", "blockKeyword", "title"}, {"reader", "regex", "blockRegex", "^title"}, {"reader", "tag", "tagId", 3}} {
		s.call(t, true, "POST", "/block/"+change.kind, map[string]any{change.key: change.v}, change.actor)
	}
	for _, kind := range []string{"hide", "keyword", "regex", "tag"} {
		r := s.call(t, true, "GET", "/block/list?type="+kind+"&page=1", nil, "reader")
		if r.BlocklistCount == nil || *r.BlocklistCount != 1 {
			t.Fatal("active rule was not listed", kind, string(r.Result))
		}
	}
	s.feed(t, 1, 3, "", "false", 2, 9)
	s.call(t, true, "DELETE", "/block/delete/keyword", map[string]string{"blockKeyword": "title"}, "reader")
	state := db.group("state", "")
	if state.Follows != 2 || state.Blocks != 4 || state.Unblocks != 1 {
		t.Fatal("durable relation or blocking facts", state)
	}
	grant := s.call(t, true, "GET", "/feed/getFeedGroupCoverUploadSignedUrl", nil, "reader")
	var cover struct{ FileName, SignedURL string }
	if err := json.Unmarshal(grant.Result, &cover); err != nil || !strings.HasPrefix(cover.FileName, "feed-group-cover-reader-") || cover.SignedURL != "https://upload.example.test/once" || signed.Load() != 1 {
		t.Fatal("bad grant", err)
	}
	create := map[string]any{"feedGroupName": "one", "withUidList": []int{2, 3, 2}, "withCustomCoverUrl": cover.FileName}
	s.call(t, true, "POST", "/feed/createFeedGroup", create, "reader")
	groups := s.groups(t, "reader")
	if len(groups) != 1 || groups[0].Owner != "reader" || !slices.Equal(groups[0].Members, []string{"orphan", "second"}) || groups[0].Cover != cover.FileName {
		t.Fatal("group owner projection", groups)
	}
	key := groups[0].UUID
	state = db.group("state", key)
	if state.Groups != 1 || state.Reservations != 1 || state.References != 1 || state.Asset != media.Fingerprint(cover.FileName) || !slices.Equal(state.Members, groups[0].Members) {
		t.Fatal("group/reference did not commit together", state)
	}
	s.feed(t, 1, 1, key, "false", 2)
	s.feed(t, 2, 1, key, "false", 2, 9)
	db.group("break-reference", key)
	s.call(t, false, "POST", "/feed/createOrEditFeedGroupInfo", map[string]string{"feedGroupUuid": key, "feedGroupName": "rollback", "feedGroupCustomCoverUrl": "alternate"}, "reader")
	db.group("allow-reference", key)
	if g := s.groups(t, "reader"); len(g) != 1 || g[0].Name != "one" || g[0].Cover != cover.FileName {
		t.Fatal("reference failure did not roll back group")
	}
	mutate := func(method, path string, ids []int, ok bool) communityReply {
		return s.call(t, ok, method, "/feed/"+path, map[string]any{"feedGroupUuid": key, "uidList": ids}, "reader")
	}
	mutate("POST", "addNewUid2FeedGroup", []int{999}, false)
	s.call(t, false, "POST", "/feed/addNewUid2FeedGroup", map[string]any{"feedGroupUuid": key, "uidList": []float64{0.5}}, "reader")
	g := groupRow(t, mutate("POST", "addNewUid2FeedGroup", []int{3, 1, 3}, true).Group)
	if !slices.Equal(g.Members, []string{"second", "reader", "orphan"}) {
		t.Fatal(g)
	}
	g = groupRow(t, mutate("POST", "removeUidFromFeedGroup", []int{2}, true).Group)
	if !slices.Equal(g.Members, []string{"second", "reader"}) {
		t.Fatal(g)
	}
	db.group("approve", "")
	s.feed(t, 1, 5, key, "false", 2, 9, 10)
	db.group("hide", "")
	s.feed(t, 1, 5, key, "false", 1, 10)
	stop()
	s, stop = start()
	defer stop()
	s.feed(t, 1, 5, key, "false", 1, 10)
	s.call(t, true, "POST", "/feed/unfollowing", map[string]int{"unfollowingUid": 2}, "reader")
	s.call(t, true, "POST", "/feed/unfollowing", map[string]int{"unfollowingUid": 3}, "reader")
	s.feed(t, 1, 5, "", `{"noFollowing":true}`, 0)
	s.feed(t, 1, 5, key, "false", 1, 10)
	g = groupRow(t, mutate("POST", "removeUidFromFeedGroup", []int{3, 1}, true).Group)
	if g.Members == nil || len(g.Members) != 0 {
		t.Fatal("empty member array", g)
	}
	s.feed(t, 1, 5, key, `{"noUserInFeedGroup":true}`, 0)
	s.call(t, true, "DELETE", "/feed/deleteFeedGroup", map[string]string{"feedGroupUuid": key}, "guest")
	if len(s.groups(t, "reader")) != 1 {
		t.Fatal("foreign owner removed group")
	}
	s.call(t, true, "DELETE", "/feed/deleteFeedGroup", map[string]string{"feedGroupUuid": key}, "reader")
	state = db.group("state", key)
	if state.Groups != 0 || state.References != 0 || state.Reservations != 1 || state.Follows != 0 || state.Unfollows != 2 {
		t.Fatal("durable cleanup", state)
	}
	t.Run("legacy groups and claims", func(t *testing.T) { verifyGroupCompatibility(t, s, db) })
}
func TestCommunityServerEditions(t *testing.T) {
	for _, ed := range []string{"sqlite", "mongo"} {
		t.Run(ed, func(t *testing.T) { verifyCommunity(t, ed) })
	}
}

func verifyGroupCompatibility(t *testing.T, s communitySite, db identityDatabase) {
	t.Helper()
	db.group("legacy-groups", "")
	groups := s.groups(t, "reader")
	if len(groups) != 2 {
		t.Fatalf("expected 2 legacy groups, got %d", len(groups))
	}
	for _, g := range groups {
		if g.UUID == "legacy" && (string(g.ID) != "9007199254740993" || g.Members == nil || len(g.Members) != 0) {
			t.Fatal("legacy list projection lost its ID or absent-members default")
		}
	}
	failed := s.call(t, false, "GET", "/feed/getFeedContent?page=1&feedGroupUuid=legacy", nil, "reader")
	if string(failed.Lonely) != `{"noUserInFeedGroup":true}` {
		t.Fatal("missing legacy membership was treated as an empty array")
	}
	limited := s.call(t, false, "POST", "/feed/addNewUid2FeedGroup", map[string]any{"feedGroupUuid": "saturated", "uidList": []int{3}}, "reader")
	if !limited.Overload || len(db.group("state", "saturated").Members) != 10000 {
		t.Fatal("overfull write was not rejected atomically")
	}
	r := s.call(t, true, "POST", "/feed/createOrEditFeedGroupInfo", map[string]string{"feedGroupUuid": "legacy", "feedGroupName": "edited", "feedGroupCustomCoverUrl": ""}, "reader")
	var full map[string]json.RawMessage
	if err := json.Unmarshal(r.Group, &full); err != nil || string(full["_id"]) != "9007199254740993" || string(full["extra"]) != `{"n":9007199254740993}` || full["uuidList"] != nil {
		t.Fatal("full edit receipt changed imported ID, extra fields, or absent membership")
	}
	// Both HTTP operations compete to seed the same historically unclaimed ID.
	type claim struct {
		actor    string
		response communityReply
		err      error
	}
	barrier := make(chan struct{})
	done := make(chan claim, 2)
	for _, actor := range []string{"reader", "guest"} {
		go func() {
			<-barrier
			reply, err := s.send(t.Context(), "POST", "/feed/createOrEditFeedGroupInfo", map[string]string{"feedGroupUuid": "sample", "feedGroupName": "claim"}, actor)
			done <- claim{actor, reply, err}
		}()
	}
	close(barrier)
	winner := ""
	for range 2 {
		got := <-done
		if got.err != nil {
			t.Fatal(got.err)
		}
		if got.response.Success {
			if winner != "" {
				t.Fatal("two owners won the same group")
			}
			winner = got.actor
		}
	}
	if winner == "" {
		t.Fatal("no owner could claim the group")
	}
	for _, g := range s.groups(t, winner) {
		if g.UUID == "sample" && g.Owner == winner && string(g.ID) == `"49c6196739e597994d5a3534"` {
			return
		}
	}
	t.Fatal("winning group did not retain deterministic creation identity")
}
