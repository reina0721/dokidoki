package arch_test

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type readCase struct {
	method, path, body, cookie, bearer, want, fragment string
	cookieCount, status                                int
	before                                             func()
}

func serveReadRequests(t *testing.T, exe string, env []string, scenarios []readCase) []string {
	t.Helper()
	socket, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := socket.Addr().String()
	_, port, err := net.SplitHostPort(address)
	if err != nil {
		t.Fatal(err)
	}
	if err := socket.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "serve")
	cmd.Env = append(env, "SystemRoot="+os.Getenv("SystemRoot"), "SERVER_ENV=dev", "SERVER_HOST=127.0.0.1", "SERVER_PORT="+port, "SERVER_TLS_MODE=proxy", "LOG_LEVEL=error")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = io.WriteString(stdin, "stop\n")
		_ = stdin.Close()
		if err := cmd.Wait(); err != nil {
			t.Error(err, stderr.String())
		}
	}()
	scan := bufio.NewScanner(stdout)
	ready := false
	for scan.Scan() {
		if scan.Text() == "matrix site ready" {
			ready = true
			break
		}
	}
	if !ready {
		t.Fatal("feed server did not become ready", scan.Err(), stderr.String())
	}
	client := http.Client{Timeout: 3 * time.Second}
	defer client.CloseIdleConnections()
	var observed []string
	for _, scenario := range scenarios {
		if scenario.before != nil {
			scenario.before()
		}
		req, err := http.NewRequestWithContext(ctx, scenario.method, "http://"+address+scenario.path, strings.NewReader(scenario.body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Cookie", scenario.cookie)
		if scenario.bearer != "" {
			req.Header.Set("Authorization", "Bearer "+scenario.bearer)
		}
		if scenario.body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		expected, status := scenario.want, scenario.status
		if status == 0 {
			status = 200
			expected += "\n"
		}
		if err != nil || resp.StatusCode != status || (scenario.want != "" && string(data) != expected) || (scenario.fragment != "" && !strings.Contains(string(data), scenario.fragment)) || len(resp.Cookies()) != scenario.cookieCount {
			t.Fatalf("%s status=%d bytes=%q want=%q err=%v", scenario.path, resp.StatusCode, data, scenario.want, err)
		}
		observed = append(observed, fmt.Sprintf("%d|%s|%q|%s", resp.StatusCode, resp.Header.Get("Content-Type"), resp.Header.Values("Set-Cookie"), data))
	}
	return observed
}
func TestFeedReplacesPrivateReadModelAndDropsDriver(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 15*time.Minute)
	type video struct {
		ID, Date, UID int64
		Owner, Title  string
		Pending       bool
	}
	rows := []video{{10, 100, 8, "orphan", "missing", false}, {11, 10, 9, "visible", "v11", false}, {12, 40, 9, "visible", "v12", false}, {13, 70, 9, "visible", "pending", true}}
	insert := func(name string, row bson.M) {
		t.Helper()
		if _, err := db.Collection(name).InsertOne(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	for _, v := range rows {
		insert("videos", bson.M{"videoUuid": fmt.Sprint("video-", v.ID), "videoId": v.ID, "uploadDate": v.Date, "uploaderUUID": v.Owner, "uploaderId": v.UID, "title": v.Title, "pendingReview": v.Pending})
	}
	authors := []string{"visible", "orphan"}
	for _, id := range authors {
		insert("followings", bson.M{"followerUuid": "reader", "followingUuid": id})
	}
	groups := map[string][]string{"visible": {"visible"}, "empty": {}}
	for id, members := range groups {
		insert("feed-groups", bson.M{"feedGroupUuid": id, "feedGroupCreatorUuid": "reader", "feedGroupName": id, "uuidList": members})
	}
	insert("user-infos", bson.M{"UUID": "visible", "uid": int64(9), "username": "Shown", "signature": "private"})
	s := readerShape{leaf: "community/relationships", unit: "feed", external: true, missing: "relationships.feed-authors",
		native:        []string{"domains.relationships.read", "domains.relationships.setup", "domains.feedgroups.authors", "domains.feedgroups.setup", "domains.videos.author-feed", "domains.videos.setup", "domains.profiles.public", "domains.profiles.setup"},
		extraRemovals: []string{"community/feedgroups", "identity/profiles", "video/videos"},
		imports:       []string{"community/relationships/internal/store", "community/feedgroups/internal/store", "video/videos/internal/store", "identity/profiles/internal/store"},
		cases: []readCase{
			readerCase("feed", "expired", 401, "auth.unauthenticated"),
			readerCase("feed?page=-3&pageSize=2", "ok", 422, "feed.invalid_pagination"),
			readerCase("feed?groupId=empty", "ok", 200, `"data":[]`),
			readerCase("feed?page=1&pageSize=2", "ok", 200, `"videoId":12`),
			readerCase("feed?page=1&pageSize=3", "ok", 200, `"total":3`),
			readerCase("feed?page=2&pageSize=2", "ok", 200, `"videoId":11`),
			readerCase("feed?page=4&pageSize=2", "ok", 200, `"data":[]`),
			readerCase("feed?groupId=visible", "ok", 200, `"uploaderUsername":"Shown"`),
			readerCase("feed?groupId=visible", "ok", 200, `"total":2`),
		}}
	s.run(t, db.Name(), map[string]any{"Rows": rows, "Authors": authors, "Groups": groups, "People": map[string]string{"visible": "Shown"}})
}
