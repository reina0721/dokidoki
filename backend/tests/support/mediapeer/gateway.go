// Package mediapeer serves a disk-backed JSON control service and the old
// multipart/TUS data plane for the replacement edition.
package mediapeer

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

//go:embed testdata/clip.mp4
var Clip []byte

//go:embed testdata/video.mpd
var manifest []byte

type Peer struct {
	Server *httptest.Server
	Key    string
	dir    string
	mu     *sync.Mutex
	now    *time.Time
}
type ticket struct {
	ID, Name, ReservationID, Owner, Purpose string
	Expires                                 int64
	Size                                    int
}
type proof struct {
	ReservationID, Owner, Purpose, Object, Version, Playback string
	Bytes                                                    int
}

func New(t testing.TB) *Peer {
	t.Helper()
	now := time.Now()
	p := &Peer{dir: t.TempDir(), Key: rand.Text(), mu: new(sync.Mutex), now: &now}
	p.Server = httptest.NewServer(http.HandlerFunc(p.serve))
	t.Cleanup(func() { p.Server.Close() })
	return p
}

// Reopen starts a fresh HTTP server on the same listener address, using the
// persisted ticket and bytes plus the same deployment signing key.
func (p *Peer) Reopen(t testing.TB) {
	t.Helper()
	addr := p.Server.Listener.Addr().String()
	p.Server.Close()
	next := &Peer{Key: p.Key, dir: p.dir, mu: p.mu, now: p.now}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(next.serve))
	srv.Listener.Close()
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	srv.Listener = listener
	next.Server = srv
	srv.Start()
	p.Server = srv
}
func (p *Peer) Advance(d time.Duration) { p.mu.Lock(); defer p.mu.Unlock(); *p.now = p.now.Add(d) }
func (p *Peer) sign(value string) string {
	m := hmac.New(sha256.New, []byte(p.Key))
	m.Write([]byte(value))
	return hex.EncodeToString(m.Sum(nil))
}
func (p *Peer) Image(name string) ([]byte, error) {
	return os.ReadFile(filepath.Join(p.dir, p.sign(name)+".bytes"))
}

func (p *Peer) serve(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if r.Method == "POST" && (r.URL.Path == "/grant-image" || r.URL.Path == "/reserve" || r.URL.Path == "/verify-upload") {
		if r.Header.Get("Authorization") != "Bearer "+p.Key {
			http.Error(w, "unauthorized", 403)
			return
		}
		p.control(w, r)
		return
	}
	if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
		http.Error(w, "unexpected application credential", 403)
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) == 3 && parts[1] == "manifest" {
		p.playback(w, r, parts[0], parts[2])
		return
	}
	if len(parts) != 2 || parts[0] != "images" && parts[0] != "tus" {
		http.NotFound(w, r)
		return
	}
	id := parts[1]
	if !safeID(id) {
		http.NotFound(w, r)
		return
	}
	var item ticket
	if !p.read(id, &item) || !hmac.Equal([]byte(r.URL.Query().Get("sig")), []byte(p.sign(r.URL.Path))) || p.now.Unix() > item.Expires {
		http.Error(w, "invalid or expired grant", 403)
		return
	}
	base := filepath.Join(p.dir, id+".bytes")
	if parts[0] == "images" {
		if item.Name == "" || r.Method != "POST" {
			http.Error(w, "invalid grant", 400)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
		file, _, err := r.FormFile("file")
		if err != nil {
			http.Error(w, "file required", 400)
			return
		}
		defer r.MultipartForm.RemoveAll()
		defer file.Close()
		raw, err := io.ReadAll(file)
		if err != nil || len(raw) == 0 {
			http.Error(w, "empty upload", 400)
			return
		}
		if _, err = os.Stat(base); !os.IsNotExist(err) {
			http.Error(w, "used", 409)
			return
		}
		if err = os.WriteFile(base, raw, 0600); err != nil {
			http.Error(w, "storage", 500)
			return
		}
		w.WriteHeader(201)
		return
	}
	body, err := os.ReadFile(base)
	if err != nil && !os.IsNotExist(err) {
		http.Error(w, "storage", 500)
		return
	}
	w.Header().Set("Tus-Resumable", "1.0.0")
	w.Header().Set("Upload-Offset", strconv.Itoa(len(body)))
	if r.Header.Get("Tus-Resumable") != "1.0.0" {
		w.WriteHeader(412)
		return
	}
	if r.Method == "HEAD" {
		w.Header().Set("Upload-Length", strconv.Itoa(item.Size))
		return
	}
	if r.Method != "PATCH" || r.Header.Get("Content-Type") != "application/offset+octet-stream" {
		w.WriteHeader(400)
		return
	}
	if r.Header.Get("Upload-Offset") != strconv.Itoa(len(body)) || len(body) == item.Size {
		w.WriteHeader(409)
		return
	}
	part, err := io.ReadAll(io.LimitReader(r.Body, int64(item.Size-len(body)+1)))
	if err != nil || len(body)+len(part) > item.Size {
		w.WriteHeader(413)
		return
	}
	body = append(body, part...)
	if err = os.WriteFile(base+".part", body, 0600); err == nil {
		err = os.Rename(base+".part", base)
	}
	if err != nil {
		http.Error(w, "storage", 500)
		return
	}
	w.Header().Set("Upload-Offset", strconv.Itoa(len(body)))
	if len(body) == item.Size {
		w.Header().Set("Stream-Media-ID", id)
		w.Header().Set("X-Completion-Receipt", id+"."+p.sign("receipt:"+id))
	}
	w.WriteHeader(204)
}
func safeID(id string) bool { b, e := hex.DecodeString(id); return e == nil && len(b) == 32 }
func (p *Peer) read(id string, dst any) bool {
	if !safeID(id) {
		return false
	}
	raw, e := os.ReadFile(filepath.Join(p.dir, id+".json"))
	return e == nil && json.Unmarshal(raw, dst) == nil
}
func (p *Peer) control(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	var in struct {
		AssetName, ReservationID, Owner, Purpose, Length, Metadata, Receipt string
		ExpiresAt                                                           time.Time
		DeclaredBytes                                                       *int
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&in) != nil {
		w.WriteHeader(400)
		return
	}
	if r.URL.Path == "/verify-upload" {
		id, signature, _ := strings.Cut(in.Receipt, ".")
		var t ticket
		if !p.read(id, &t) || t.Purpose != "video-stream" || !hmac.Equal([]byte(signature), []byte(p.sign("receipt:"+id))) {
			w.WriteHeader(403)
			return
		}
		b, e := os.ReadFile(filepath.Join(p.dir, id+".bytes"))
		if e != nil || len(b) != t.Size {
			w.WriteHeader(409)
			return
		}
		v := sha256.Sum256(b)
		json.NewEncoder(w).Encode(proof{t.ReservationID, t.Owner, t.Purpose, id, hex.EncodeToString(v[:]), p.Server.URL + "/" + id + "/manifest/video.mpd", len(b)})
		return
	}
	item := ticket{ID: p.sign(in.AssetName), Name: in.AssetName, Expires: in.ExpiresAt.Unix()}
	sub := "/images/"
	if r.URL.Path == "/reserve" {
		if in.ReservationID == "" || in.Owner == "" || in.Purpose != "video-stream" || in.DeclaredBytes == nil || *in.DeclaredBytes < 1 || *in.DeclaredBytes > 2<<20 || strconv.Itoa(*in.DeclaredBytes) != in.Length {
			w.WriteHeader(400)
			return
		}
		item = ticket{ID: p.sign(in.ReservationID), ReservationID: in.ReservationID, Owner: in.Owner, Purpose: in.Purpose, Size: *in.DeclaredBytes, Expires: p.now.Add(time.Hour).Unix()}
		sub = "/tus/"
	} else if in.AssetName == "" || in.ExpiresAt.IsZero() {
		w.WriteHeader(400)
		return
	}
	raw, _ := json.Marshal(item)
	f, e := os.OpenFile(filepath.Join(p.dir, item.ID+".json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		w.WriteHeader(409)
		return
	}
	_, e = f.Write(raw)
	closeErr := f.Close()
	if e != nil || closeErr != nil {
		w.WriteHeader(500)
		return
	}
	path := sub + item.ID
	destination := p.Server.URL + path + "?sig=" + p.sign(path)
	if item.Name != "" {
		json.NewEncoder(w).Encode(map[string]string{"Filename": item.Name, "URL": destination})
		return
	}
	json.NewEncoder(w).Encode(map[string]string{"Location": destination})
}
func (p *Peer) playback(w http.ResponseWriter, r *http.Request, id, resource string) {
	var t ticket
	if !p.read(id, &t) || t.Purpose != "video-stream" {
		http.NotFound(w, r)
		return
	}
	b, e := os.ReadFile(filepath.Join(p.dir, id+".bytes"))
	if e != nil || !bytes.Equal(b, Clip) {
		http.NotFound(w, r)
		return
	}
	switch resource {
	case "video.mpd":
		w.Header().Set("Content-Type", "application/dash+xml")
		http.ServeContent(w, r, resource, time.Time{}, bytes.NewReader(manifest))
	case "init.mp4", "frame-1.m4s":
		start := bytes.Index(b, []byte("styp")) - 4
		if start <= 0 {
			http.Error(w, "invalid fixture media", 500)
			return
		}
		if resource == "init.mp4" {
			b = b[:start]
		} else {
			b = b[start:]
		}
		w.Header().Set("Content-Type", "video/mp4")
		http.ServeContent(w, r, resource, time.Time{}, bytes.NewReader(b))
	default:
		http.NotFound(w, r)
	}
}
