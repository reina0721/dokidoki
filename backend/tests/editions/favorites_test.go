package editions_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/siteprocess"
)

type site struct {
	client     *http.Client
	url, token string
}

func (s site) request(ctx context.Context, method, path, data, token string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, method, s.url+path, strings.NewReader(data))
	if err != nil {
		return "", err
	}
	req.Header.Set("Origin", "https://reader.example")
	req.Header.Set("Cookie", "uid=7; token="+token)
	if data != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	response, err := s.client.Do(req)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return "", err
	}
	expectedType := "application/json"
	if strings.HasPrefix(path, "/favorites") {
		expectedType = "application/json; charset=utf-8"
		if response.Header.Get("Cache-Control") != "no-store" || len(response.Header.Values("Set-Cookie")) != 0 {
			return "", errors.New("unexpected favorites response policy")
		}
	}
	if response.Header.Get("Content-Type") != expectedType || response.Header.Get("Content-Length") != strconv.Itoa(len(body)) || response.Header.Get("Vary") != "Origin" || response.Header.Get("Access-Control-Allow-Origin") != "https://reader.example" || response.Header.Get("Access-Control-Allow-Credentials") != "true" {
		return "", errors.New("unexpected response headers")
	}
	return string(body), err
}
func (s site) expect(t *testing.T, method, path, data, token, want string) {
	t.Helper()
	got, err := s.request(t.Context(), method, path, data, token)
	if err != nil || got != want {
		t.Fatalf("%s %s: %v\ngot  %q\nwant %q", method, path, err, got, want)
	}
}

func TestFavoritesServerEditions(t *testing.T) {
	for _, edition := range []string{"sqlite", "mongo"} {
		t.Run(edition, func(t *testing.T) {
			binary := buildRelease(t, edition)
			token := rand.Text()
			var db database
			if edition == "sqlite" {
				db = sqliteWitness(t, token)
			} else {
				db = mongoWitness(t, token)
			}
			start := func() (site, func()) {
				settings := append(slices.Clone(db.settings), "CORS_ALLOWED_ORIGINS=https://reader.example", "ADMISSION_ALLOWED_ORIGINS=https://reader.example", "ADMISSION_ENFORCE_ORIGIN=guarded")
				client, url, stop := siteprocess.StartWithReadiness(t, binary, t.TempDir(), settings, http.StatusOK)
				return site{client, url, token}, stop
			}
			first, stop := start()
			first.expect(t, "GET", "/healthz", "", "", `{"status":"ok"}`)
			first.expect(t, "GET", "/readyz", "", "", `{"status":"ready"}`)
			db.seed(t)
			first.expect(t, "GET", "/favorites", "", "bad-token", "{\"success\":false,\"message\":\"获取收藏夹失败，用户校验失败\"}\n")
			first.expect(t, "GET", "/favorites", "", token, "{\"success\":true,\"message\":\"收藏夹列表为空\",\"result\":[]}\n")
			created, err := first.request(t.Context(), "POST", "/favorites/create", `{"favoritesTitle":"星","favoritesBio":null}`, token)
			if err != nil {
				t.Fatal(err)
			}
			sample := db.state(t)
			if len(sample.Rows) != 1 || sample.Counter != 23 {
				t.Fatal("restored high-water mark was not advanced atomically")
			}
			row := sample.Rows[0]
			if row.Number != 23 || row.At <= 0 || row.Title != "星" || !regexp.MustCompile(`^[0-9a-f]{24}$`).MatchString(row.ID) {
				t.Fatal("unexpected persisted folder identity")
			}
			shared := fmt.Sprintf(`"favoritesBio":null,"favoritesCreateDateTime":%d,"favoritesId":23,"favoritesTitle":"星","favoritesVisibility":-1`, row.At)
			want := fmt.Sprintf(`{"success":true,"message":"创建收藏夹成功","result":{"__v":0,"_id":%q,"createDateTime":%d,"creator":7,"editDateTime":%d,"editor":[],%s}}`+"\n", row.ID, row.At, row.At, shared)
			if created != want {
				t.Fatalf("created folder does not agree with independent storage: %q", created)
			}
			list := fmt.Sprintf(`{"success":true,"message":"获取收藏夹列表成功","result":[{"_id":%q,"creator":7,"editor":[],%s}]}`+"\n", row.ID, shared)
			first.expect(t, "GET", "/favorites", "", token, list)
			first.expect(t, "POST", "/favorites/create", `{"favoritesTitle":"abort"}`, token, "{\"success\":false,\"message\":\"创建收藏夹失败，数据存储时出错\"}\n")
			rolled := db.state(t)
			if rolled.Counter != sample.Counter || !slices.Equal(rolled.Rows, sample.Rows) {
				t.Fatal("failed insert consumed a number or persisted a folder")
			}
			stop()

			second, stopAgain := start()
			second.expect(t, "GET", "/favorites", "", token, list)
			peer, stopPeer := start()
			const writers = 4
			completed := make(chan error, writers)
			for n := range writers {
				go func() {
					data := fmt.Sprintf(`{"favoritesTitle":"parallel-%d"}`, n)
					writer := second
					if n%2 == 1 {
						writer = peer
					}
					wire, err := writer.request(t.Context(), "POST", "/favorites/create", data, token)
					var reply struct{ Success bool }
					if err == nil && (json.Unmarshal([]byte(wire), &reply) != nil || !reply.Success) {
						err = errors.New("concurrent save rejected")
					}
					completed <- err
				}()
			}
			for range writers {
				if err := <-completed; err != nil {
					t.Error(err)
				}
			}
			final := db.state(t)
			if len(final.Rows) != writers+1 || final.Counter != 23+writers {
				t.Fatal("concurrent saves lost a committed folder or number")
			}
			for i, record := range final.Rows {
				if record.Number != 23+int64(i) {
					t.Fatal("lost or duplicated a folder number")
				}
			}
			stopPeer()
			stopAgain()
			if edition == "sqlite" {
				settings := append(slices.Clone(db.settings), "CORS_ALLOWED_ORIGINS=https://reader.example", "ADMISSION_ALLOWED_ORIGINS=https://reader.example", "ADMISSION_ENFORCE_ORIGIN=guarded", "SQLITE_MODE=reader")
				client, url, stopRead := siteprocess.StartWithReadiness(t, binary, t.TempDir(), settings, http.StatusServiceUnavailable)
				r, err := client.Get(url + "/readyz")
				if err != nil {
					t.Fatal(err)
				}
				body, err := io.ReadAll(r.Body)
				r.Body.Close()
				if err != nil || r.StatusCode != 503 || r.Header.Get("Cache-Control") != "no-store" || string(body) != `{"status":"unavailable"}` {
					t.Fatal("read-only connection passed the writer probe")
				}
				(site{client, url, token}).expect(t, "POST", "/favorites/create", `{"favoritesTitle":"forbidden"}`, token, "{\"success\":false,\"message\":\"创建收藏夹失败，数据存储时出错\"}\n")
				stopRead()
				unchanged := db.state(t)
				if unchanged.Counter != final.Counter || !slices.Equal(unchanged.Rows, final.Rows) {
					t.Fatal("read-only edition changed state")
				}
			}
		})
	}
}
