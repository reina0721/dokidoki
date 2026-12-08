package socialreplacement_test

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/socialreplacement"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

func TestSixRegisteredRoutes(t *testing.T) {
	dir := t.TempDir()
	const facts = `{
		"comments":[{"commentId":"c-71","floor":9007199254740993,"text":"alternate comment"}],
		"danmaku":[{"danmakuId":"m-72","partId":1,"timeSeconds":3.5,"text":"alternate danmaku","color":null,"mode":"scroll","fontSize":"small","pool":"standard"}],
		"tags":[{"tagId":74,"displayName":"alternate","names":[]}],
		"favorites":[{"favoriteId":75,"ownerUid":7,"description":null,"title":"alternate folder","visibility":"private"}],
		"feedgroups":[{"groupId":"g-76","name":"alternate group","memberIds":[]}]
	}`
	if err := os.WriteFile(filepath.Join(dir, "facts.json"), []byte(facts), 0600); err != nil {
		t.Fatal(err)
	}
	seed := map[string]int{}
	for i := range 18 {
		seed[strconv.Itoa(i)] = 1
	}
	path := filepath.Join(dir, "votes.json")
	data, err := json.Marshal(map[string]map[string]int{"73": seed})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	config := map[string]string{"SOCIAL_FIXTURE_DIRECTORY": dir, "SERVER_ENV": "dev", "SERVER_TLS_MODE": "proxy", "SERVER_HOST": "127.0.0.1", "SERVER_PORT": port}
	plan, err := assemble.Build(t.Context(), socialreplacement.Catalog(), func(context.Context, []string) (map[string]string, error) { return config, nil })
	if err != nil {
		t.Fatal(err)
	}
	app, err := host.New(plan, host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	if err = app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := app.Stop(ctx); err != nil {
			t.Error(err)
		}
	}()
	client := http.Client{Timeout: 5 * time.Second}
	defer client.CloseIdleConnections()
	const credentials = "Bearer ok"
	const page = `,"meta":{"page":{"page":1,"pageSize":20,"total":1,"hasMore":false}}}`
	for _, r := range []struct{ owner, method, path, body, auth, want string }{
		{"comments", "GET", "/api/v1/videos/71/comments?page=2&pageSize=3", "", "", `{"data":[{"commentId":"c-71","floor":9007199254740993,"author":{"uid":0},"text":"alternate comment","upvotes":0,"downvotes":0}],"meta":{"page":{"page":2,"pageSize":3,"total":8,"hasMore":true}}}`},
		{"danmaku", "GET", "/api/v1/videos/72/danmaku", "", credentials, `{"data":[{"danmakuId":"m-72","partId":1,"timeSeconds":3.5,"text":"alternate danmaku","color":"","mode":"scroll","fontSize":"small","pool":"standard","upvoteCount":0}]}`},
		{"votes", "PUT", "/api/v1/videos/73/vote", `{"direction":"up"}`, credentials, `{"data":{"videoUuid":"video-73","videoId":73,"upvotes":19,"downvotes":0,"viewerVote":"up"}}`},
		{"tags", "GET", "/api/v1/tags?query=alternate", "", "", `{"data":[{"tagId":74,"defaultLocale":"","displayName":"alternate","displayLocale":"","names":[]}]` + page},
		{"favorites", "GET", "/api/v1/me/favorites", "", credentials, `{"data":[{"favoriteId":75,"ownerUid":7,"title":"alternate folder","visibility":"private"}]` + page},
		{"feedgroups", "GET", "/api/v1/me/feed-groups", "", credentials, `{"data":[{"groupId":"g-76","name":"alternate group","memberIds":[]}]` + page},
	} {
		t.Run(r.owner, func(t *testing.T) {
			req, err := http.NewRequestWithContext(t.Context(), r.method, "http://"+addr+r.path, strings.NewReader(r.body))
			if err != nil {
				t.Fatal(err)
			}
			if r.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			if r.auth != "" {
				req.Header.Set("Authorization", r.auth)
			}
			resp, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			b, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != http.StatusOK || len(resp.Cookies()) != 0 || string(b) != r.want+"\n" {
				t.Fatalf("%s: status %d cookies %v body %s", r.path, resp.StatusCode, resp.Cookies(), b)
			}
		})
	}
	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var persisted map[string]map[string]int
	if err = json.Unmarshal(data, &persisted); err != nil {
		t.Fatal(err)
	}
	if len(persisted["73"]) != 19 || persisted["73"]["reader"] != 1 {
		t.Fatalf("HTTP vote did not update the independent file: %v", persisted)
	}

}
