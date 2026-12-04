package compat_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestNeutralityVideoPublicationWire(t *testing.T) {
	const grant = "https://fixture.invalid/upload"
	names := make(chan string, 2)
	var failSign, failIndex atomic.Bool
	var indexed atomic.Bool
	var writes, deletes atomic.Int32
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST" && r.URL.Path == "/sign":
			if err := r.ParseMultipartForm(4096); err != nil {
				t.Error(err)
				http.Error(w, "invalid form", 400)
				return
			}
			defer r.MultipartForm.RemoveAll()
			if r.Header.Get("Authorization") != "Bearer local" {
				t.Error("missing image credentials")
			}
			select {
			case names <- r.FormValue("id"):
			default:
				t.Error("unexpected image request")
			}
			if failSign.Load() {
				http.Error(w, "unavailable", 503)
				return
			}
			io.WriteString(w, `{"success":true,"result":{"uploadURL":"`+grant+`"}}`)
		case r.Method == "PUT" && r.URL.Path == "/videos/_doc/1" && r.URL.Query().Get("refresh") == "true":
			writes.Add(1)
			var doc struct {
				KVID  int64
				Title string
			}
			if err := json.NewDecoder(r.Body).Decode(&doc); err != nil || doc.KVID != 1 || doc.Title != "Song" {
				t.Error("invalid index document", doc, err)
			}
			if failIndex.Load() {
				http.Error(w, "unavailable", 503)
				return
			}
			indexed.Store(true)
			io.WriteString(w, `{"result":"updated"}`)
		case r.Method == "POST" && r.URL.Path == "/videos/_delete_by_query" && r.URL.Query().Get("refresh") == "true":
			deletes.Add(1)
			var q struct {
				Query struct{ Term struct{ KVID int64 } }
			}
			if err := json.NewDecoder(r.Body).Decode(&q); err != nil || q.Query.Term.KVID != 1 {
				t.Error("invalid index delete", q, err)
			}
			if failIndex.Load() {
				http.Error(w, "unavailable", 503)
				return
			}
			indexed.Store(false)
			io.WriteString(w, `{"deleted":1}`)
		default:
			t.Error("unexpected upstream operation", r.Method, r.URL)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(remote.Close)
	s := newNeutralityContentSite(t, map[string]string{"CF_IMAGES_ENDPOINT_URL": remote.URL + "/sign", "CF_IMAGES_TOKEN": "local", "ELASTICSEARCH_CLUSTER_HOST": remote.URL, "ELASTICSEARCH_ADMIN_USERNAME": "local", "ELASTICSEARCH_ADMIN_PASSWORD": "local", "ELASTICSEARCH_VIDEO_INDEX": "videos"})
	readName := func() string {
		t.Helper()
		select {
		case n := <-names:
			if !regexp.MustCompile(`^video-cover-7-[a-f0-9]{32}-[0-9]{13}$`).MatchString(n) {
				t.Fatal("unexpected upstream filename", n)
			}
			return n
		default:
			t.Fatal("missing upstream signing request")
			return ""
		}
	}
	cover := s.request(t, "GET", "/video/cover/preUpload", "")
	name := readName()
	checkNeutralityContent(t, cover, fmt.Sprintf(`{"message":"获取视频封面图上传预签名 URL 成功","result":{"fileName":%q,"signedUrl":%q},"success":true}`, name, grant))
	countContentRows(t, s.ctx, s.db, "media-asset-reservations", bson.M{"name": name, "purpose": "video-cover", "owner": "7", "status": "issued"}, 1)
	failSign.Store(true)
	cover = s.request(t, "GET", "/video/cover/preUpload", "")
	other := readName()
	assertContentWire(t, cover, 204, "", http.Header{"Content-Type": nil, "Cache-Control": nil, "Content-Length": nil, "Set-Cookie": nil, "Access-Control-Allow-Origin": {contentOrigin}, "Access-Control-Allow-Credentials": {"true"}, "Vary": {"Origin"}})
	countContentRows(t, s.ctx, s.db, "media-asset-reservations", bson.M{"name": other, "owner": "7", "status": "issuing-unknown"}, 1)
	upload := fmt.Sprintf(`{"title":"Song","videoPart":[{"id":0,"videoPartTitle":"Part","link":"test-link"}],"image":%q,"uploaderId":7,"duration":3.5,"videoCategory":"music","copyright":"original","originalAuthor":"Author","originalLink":"source","pushToFeed":false,"ensureOriginal":true,"videoTagList":[{"tagId":7,"tagNameList":[{"lang":"ja","tagName":[{"name":"歌","isDefault":true}]}]}]}`, name)
	got := s.request(t, "POST", "/video/upload", upload)
	checkNeutralityContent(t, got, `{"success":true,"message":"视频上传成功","videoId":1}`)
	countContentRows(t, s.ctx, s.db, "videos", bson.M{"videoId": 1, "pendingReview": true, "uploaderUUID": "reader", "title": "Song", "image": name}, 1)
	const id = `{"videoId":1}`
	const approve = "/video/pending/approved"
	failIndex.Store(true)
	checkNeutralityContent(t, s.request(t, "POST", approve, id), `{"success":false,"message":"通过一个待审核视频时出错，请求更新时出错"}`)
	countContentRows(t, s.ctx, s.db, "videos", bson.M{"videoId": 1, "pendingReview": true}, 1)
	failIndex.Store(false)
	checkNeutralityContent(t, s.request(t, "POST", approve, id), `{"success":true,"message":"通过待审核视频成功"}`)
	countContentRows(t, s.ctx, s.db, "videos", bson.M{"videoId": 1, "pendingReview": false}, 1)
	if !indexed.Load() || writes.Load() < 2 {
		t.Fatal("published document missing from index")
	}
	failIndex.Store(true)
	checkNeutralityContent(t, s.request(t, "DELETE", "/video/delete", id), `{"success":false,"message":"删除一个视频失败，删除视频失败"}`)
	countContentRows(t, s.ctx, s.db, "videos", bson.M{"videoId": 1, "pendingReview": false}, 1)
	countContentRows(t, s.ctx, s.db, "removed-videos", bson.M{"videoId": 1}, 0)
	failIndex.Store(false)
	checkNeutralityContent(t, s.request(t, "DELETE", "/video/delete", id), `{"success":true,"message":"删除视频成功"}`)
	countContentRows(t, s.ctx, s.db, "videos", bson.M{"videoId": 1}, 0)
	countContentRows(t, s.ctx, s.db, "removed-videos", bson.M{"videoId": 1, "_operatorUUID_": "reader", "_operatorUid_": 7, "image": name}, 1)
	if indexed.Load() || deletes.Load() < 2 {
		t.Fatal("published document still in index")
	}
}

type neutralitySecretTransport struct {
	t     *testing.T
	calls atomic.Int32
}

func (s *neutralitySecretTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	if r.Method != "POST" || r.URL.Scheme != "https" || r.URL.Host != "secretsmanager.us-east-1.amazonaws.com" || r.URL.Path != "/" || string(raw) != `{"SecretId":"synthetic-console"}` || r.Header.Get("X-Amz-Target") != "secretsmanager.GetSecretValue" || !strings.Contains(r.Header.Get("Authorization"), "Credential=fixture-id/") {
		s.t.Error("unexpected Secrets Manager request")
		return nil, fmt.Errorf("unexpected request")
	}
	s.calls.Add(1)
	status := 200
	body := `{"SecretString":"{\"stage\":\"fixture\",\"enabled\":true}"}`
	if s.calls.Load() > 1 {
		status = 400
		body = `{"__type":"InvalidRequestException","message":"fixture failure"}`
	}
	return &http.Response{StatusCode: status, Request: r, Header: http.Header{"Content-Type": {"application/x-amz-json-1.1"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestNeutralitySiteSecretWire(t *testing.T) {
	// The released AWS adapter signs its SDK-chosen endpoint. Isolate the
	// test-owned default transport from all other tests and their goroutines.
	const child = "DOKIDOKI_TEST_NEUTRALITY_SECRET_CHILD"
	if os.Getenv(child) != "1" {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestNeutralitySiteSecretWire$", "-test.count=1")
		cmd.Env = append(os.Environ(), child+"=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("isolated secret fixture: %v\n%s", err, out)
		}
		return
	}
	upstream := &neutralitySecretTransport{t: t}
	original := http.DefaultTransport
	http.DefaultTransport = upstream
	defer func() { http.DefaultTransport = original }()
	s := newNeutralityContentSite(t, map[string]string{"AWS_SECRET_REGION": "us-east-1", "AWS_SECRET_ACCESS_KEY": "fixture-id", "AWS_SECRET_ACCESS_SECRET": "fixture-key", "AWS_STAGING_BACKEND_SECRET_ID": "synthetic-console"})
	const path = "/secret/getStgEnvBackEndSecret"
	if _, err := s.db.Collection("rbac-roles").UpdateOne(s.ctx, bson.M{"roleName": "member"}, bson.M{"$addToSet": bson.M{"apiPathPermissions": path}}); err != nil {
		t.Fatal(err)
	}
	checkNeutralityContent(t, s.request(t, "GET", path, ""), `{"success":true,"message":"获取预生产环境后端环境变量机密成功","result":{"envs":{"enabled":true,"stage":"fixture"}}}`)
	checkNeutralityContent(t, s.request(t, "GET", path, ""), `{"success":false,"message":"获取预生产环境后端环境变量机密时出错，获取数据失败","result":{}}`)
	if upstream.calls.Load() != 2 {
		t.Fatalf("Secrets Manager calls: %d", upstream.calls.Load())
	}
}
