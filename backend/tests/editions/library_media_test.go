package editions_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type libraryMediaPeer struct {
	secret  string
	expires int64
	server  *httptest.Server
	mu      sync.Mutex
	images  map[string][]byte
	streams map[string]*testVideoUpload
}

type testVideoUpload struct {
	data []byte
	size int
	id   string
}

func newLibraryMediaPeer(t *testing.T) *libraryMediaPeer {
	t.Helper()
	p := &libraryMediaPeer{secret: rand.Text(), expires: time.Now().Add(time.Hour).Unix(), images: map[string][]byte{}, streams: map[string]*testVideoUpload{}}
	p.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		defer p.mu.Unlock()
		grant := func() bool { return r.Header.Get("Authorization") == "Bearer edition-media" }
		switch {
		case r.Method == "POST" && r.URL.Path == "/sign":
			if !grant() || r.ParseMultipartForm(4096) != nil {
				http.Error(w, "invalid signing request", 400)
				return
			}
			defer r.MultipartForm.RemoveAll()
			id := r.FormValue("id")
			if id == "" || r.FormValue("expiry") == "" {
				http.Error(w, "missing expiry or ID", 400)
				return
			}
			p.images[id] = nil
			fmt.Fprintf(w, `{"success":true,"result":{"uploadURL":%q}}`, p.grant("/images/"+id))
		case r.URL.Path == "/stream" && r.Method == "POST":
			if !grant() || r.Header.Get("Tus-Resumable") != "1.0.0" {
				http.Error(w, "invalid stream grant", 400)
				return
			}
			n, err := strconv.Atoi(r.Header.Get("Upload-Length"))
			if err != nil || n < 1 {
				http.Error(w, "bad length", 400)
				return
			}
			id := strconv.Itoa(len(p.streams) + 1)
			path := "/direct/video/" + id
			p.streams[path] = &testVideoUpload{size: n, id: "fixture-stream-" + id}
			w.Header().Set("Location", p.grant(path))
			w.WriteHeader(201)
		case r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "":
			http.Error(w, "credentials sent to data endpoint", 403)
		case (strings.HasPrefix(r.URL.Path, "/images/") || strings.HasPrefix(r.URL.Path, "/direct/video/")) && (!hmac.Equal([]byte(r.URL.Query().Get("sig")), []byte(p.signature(r.URL.Path))) || r.URL.Query().Get("exp") != strconv.FormatInt(p.expires, 10) || time.Now().Unix() > p.expires):
			http.Error(w, "invalid data signature", 403)
		case strings.HasPrefix(r.URL.Path, "/images/") && r.Method == "POST":
			key := strings.TrimPrefix(r.URL.Path, "/images/")
			old, ok := p.images[key]
			if !ok || old != nil {
				http.Error(w, "invalid or consumed grant", 403)
				return
			}
			file, _, err := r.FormFile("file")
			if err != nil {
				http.Error(w, "no image", 400)
				return
			}
			defer file.Close()
			b, err := io.ReadAll(file)
			if err != nil || len(b) == 0 {
				http.Error(w, "empty image", 400)
				return
			}
			p.images[key] = b
			fmt.Fprintf(w, `{"size":%d,"sha256":"%x"}`, len(b), sha256.Sum256(b))
		case strings.HasPrefix(r.URL.Path, "/direct/video/"):
			stream, ok := p.streams[r.URL.Path]
			if !ok {
				w.WriteHeader(404)
				return
			}
			w.Header().Set("Tus-Resumable", "1.0.0")
			w.Header().Set("Upload-Offset", strconv.Itoa(len(stream.data)))
			if stream.size == 0 {
				w.WriteHeader(404)
				return
			}
			if r.Method == "HEAD" {
				w.WriteHeader(200)
				return
			}
			if r.Method != "PATCH" || r.Header.Get("Upload-Offset") != strconv.Itoa(len(stream.data)) {
				w.WriteHeader(409)
				return
			}
			data, err := io.ReadAll(r.Body)
			if err != nil || len(stream.data)+len(data) > stream.size {
				w.WriteHeader(400)
				return
			}
			stream.data = append(stream.data, data...)
			w.Header().Set("Upload-Offset", strconv.Itoa(len(stream.data)))
			if len(stream.data) == stream.size {
				w.Header().Set("Stream-Media-ID", stream.id)
				w.Header().Set("X-Content-SHA256", fmt.Sprintf("%x", sha256.Sum256(stream.data)))
			}
			w.WriteHeader(204)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(p.server.Close)
	return p
}
func (p *libraryMediaPeer) signature(path string) string {
	mac := hmac.New(sha256.New, []byte(p.secret))
	fmt.Fprintf(mac, "%s\n%d", path, p.expires)
	return hex.EncodeToString(mac.Sum(nil))
}
func (p *libraryMediaPeer) grant(path string) string {
	return p.server.URL + path + "?exp=" + strconv.FormatInt(p.expires, 10) + "&sig=" + p.signature(path)
}

type mediaEvidence struct{ Avatar, Cover, Stream string }

func (p *libraryMediaPeer) env() []string {
	return []string{"CF_IMAGES_ENDPOINT_URL=" + p.server.URL + "/sign", "CF_IMAGES_TOKEN=edition-media", "CF_STREAM_TUS_ENDPOINT_URL=" + p.server.URL + "/stream", "CF_STREAM_TOKEN=edition-media"}
}
func libraryMedia(t *testing.T, s librarySite, db identityDatabase, p *libraryMediaPeer) mediaEvidence {
	var assets mediaEvidence
	t.Helper()
	for _, tc := range []struct{ path, kind string }{{"/user/avatar/preUpload", "avatar"}, {"/video/cover/preUpload", "video-cover"}, {"/feed/getFeedGroupCoverUploadSignedUrl", "feed-group-cover"}} {
		grant := s.call(t, true, "GET", tc.path, nil, "reader")
		var key, url string
		if tc.kind == "avatar" {
			key = value[string](t, grant["userAvatarFilename"])
			url = value[string](t, grant["userAvatarUploadSignedUrl"])
		} else {
			out := value[wire](t, grant["result"])
			key = value[string](t, out["fileName"])
			url = value[string](t, out["signedUrl"])
		}
		if tc.kind == "video-cover" {
			assets.Cover = key
		}
		prefix := tc.kind + "-1-"
		if tc.kind == "feed-group-cover" {
			prefix = "feed-group-cover-reader-"
		}
		if !strings.HasPrefix(key, prefix) || url != p.grant("/images/"+key) {
			t.Fatal("asset grant", key, url)
		}
		// A valid 1x1 PNG, uploaded as a client multipart file to the returned URL.
		img, err := hex.DecodeString("89504e470d0a1a0a0000000d4948445200000001000000010804000000b51c0c020000000b4944415478da6364f80f00010501012718e3660000000049454e44ae426082")
		if err != nil {
			t.Fatal(err)
		}
		var body bytes.Buffer
		parts := multipart.NewWriter(&body)
		f, err := parts.CreateFormFile("file", tc.kind+".png")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write(img); err != nil {
			t.Fatal(err)
		}
		if err = parts.Close(); err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequestWithContext(t.Context(), "POST", url, &body)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", parts.FormDataContentType())
		res, err := p.server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil || res.StatusCode != 200 || string(raw) != fmt.Sprintf(`{"size":%d,"sha256":"%x"}`, len(img), sha256.Sum256(img)) {
			t.Fatal("image transfer", res.StatusCode, string(raw), err)
		}
		if tc.kind == "feed-group-cover" {
			s.call(t, true, "POST", "/feed/createFeedGroup", map[string]any{"feedGroupName": "Library covers", "withUidList": []int{3}, "withCustomCoverUrl": key}, "reader")
			groups := value[[]wire](t, s.call(t, true, "GET", "/feed/getFeedGroupList", nil, "reader")["result"])
			if len(groups) != 1 {
				t.Fatal(groups)
			}
			id := value[string](t, groups[0]["feedGroupUuid"])
			if state := db.group("state", id); state.GroupID != id || state.Asset != media.Fingerprint(key) || state.Cover != key {
				t.Fatal("cover and group reference", state)
			}
		}
		if tc.kind == "avatar" {
			input := map[string]any{"username": "ReaderNew", "avatar": key}
			db.library("break-reference")
			s.call(t, false, "POST", "/user/update/info", input, "reader")
			if state := db.library("state"); state.Avatar != "" || state.References != 0 {
				t.Fatal("failed reference committed entity", state)
			}
			db.library("allow-reference")
			s.call(t, true, "POST", "/user/update/info", input, "reader")
			if state := db.library("state"); state.Asset != media.Fingerprint(key) || state.Avatar != key {
				t.Fatal("avatar and reference", state)
			}
		}
	}
	assets.Avatar = db.library("state").Avatar
	assets.Stream = transferVideoBytes(t, s, p, []byte("resumable data from an independent client"))
	return assets
}
func transferVideoBytes(t *testing.T, s librarySite, p *libraryMediaPeer, data []byte) string {
	t.Helper()
	status, h, raw, err := s.request(t.Context(), "POST", "/video/tus", nil, "reader", http.Header{"Upload-Length": {strconv.Itoa(len(data))}, "Upload-Metadata": {"filename dm90ZS5tcDQ="}})
	loc := h.Get("Location")
	if err != nil || status != 200 || string(raw) != "true" || !strings.HasPrefix(loc, p.server.URL+"/direct/video/") {
		t.Fatalf("TUS grant %d %q %q %v", status, raw, loc, err)
	}
	bad, err := http.NewRequestWithContext(t.Context(), "HEAD", loc, nil)
	if err != nil {
		t.Fatal(err)
	}
	query := bad.URL.Query()
	query.Set("sig", "invalid")
	bad.URL.RawQuery = query.Encode()
	denied, err := p.server.Client().Do(bad)
	if err != nil {
		t.Fatal(err)
	}
	denied.Body.Close()
	if denied.StatusCode != 403 {
		t.Fatal("tampered data grant accepted", denied.StatusCode)
	}
	send := func(method string, off int, chunk []byte, want int) http.Header {
		req, err := http.NewRequestWithContext(t.Context(), method, loc, bytes.NewReader(chunk))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Tus-Resumable", "1.0.0")
		if method == "PATCH" {
			req.Header.Set("Content-Type", "application/offset+octet-stream")
			req.Header.Set("Upload-Offset", strconv.Itoa(off))
		}
		res, err := p.server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != want {
			t.Fatal("data transfer", method, res.StatusCode)
		}
		return res.Header
	}
	if a := send("PATCH", 0, data[:9], 204); a.Get("Upload-Offset") != "9" {
		t.Fatal(a)
	}
	send("PATCH", 0, data[:9], 409)
	if a := send("HEAD", 0, nil, 200); a.Get("Upload-Offset") != "9" {
		t.Fatal(a)
	}
	done := send("PATCH", 9, data[9:], 204)
	if done.Get("Upload-Offset") != strconv.Itoa(len(data)) || !strings.HasPrefix(done.Get("Stream-Media-ID"), "fixture-stream-") || done.Get("X-Content-SHA256") != fmt.Sprintf("%x", sha256.Sum256(data)) {
		t.Fatal(done)
	}
	return done.Get("Stream-Media-ID")
}
