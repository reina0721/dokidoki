package editions_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"github.com/reina0721/dokidoki/backend/tests/editions/testdata/videofacts"

	"encoding/xml"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"

	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/media"

	"github.com/reina0721/dokidoki/backend/tests/support/mediapeer"
	"github.com/reina0721/dokidoki/backend/tests/support/siteprocess"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
	"github.com/reina0721/dokidoki/backend/tools/edition/selection"
)

// Exercise the same uploads as the cold release gate using the complete edition without removing source directories.
func TestIndependentMediaGateways(t *testing.T) {
	bin := buildProductCommand(t, "sqlite", "server", "serverfull", []string{"extensions/integrations/imagegateway", "extensions/integrations/videogateway"}, func(t *testing.T, dir string) {
		replaceProductProvider(t, dir, "integrations.image-upload.sign", "integrations.image-gateway.sign")
		replaceProductProvider(t, dir, "integrations.video-upload.reserve", "integrations.video-gateway.reserve")
	})
	for _, kind := range []string{"image", "video"} {
		t.Run(kind, func(t *testing.T) { checkGatewayReplacement(t, kind, bin) })
	}
}
func TestMongoVideoGatewayCompletionProcess(t *testing.T) {
	bin := buildProductCommand(t, "mongo", "server", "serverfull", []string{"extensions/integrations/videogateway"}, func(t *testing.T, dir string) {
		replaceProductProvider(t, dir, "integrations.video-upload.reserve", "integrations.video-gateway.reserve")
	})
	checkMediaGateway(t, "mongo", "video", bin)
}

func checkGatewayReplacement(t *testing.T, kind, binary string) {
	t.Helper()
	checkMediaGateway(t, "sqlite", kind, binary)
}
func checkMediaGateway(t *testing.T, engine, kind, binary string) {
	t.Helper()
	db := identityStorage(t, engine)
	peer := mediapeer.New(t)
	upstream := videoUpstream(t)
	env := slices.Concat(db.Writer, db.Audit, upstream.env(), []string{
		"AUDIT_JOURNAL_PATH=" + filepath.Join(testcheckout.PrivateDir(t), "audit.db"), "AUDIT_RETENTION_DAYS=30", "AUDIT_DESTINATION_ID=media-replacement",
		"IMAGE_GATEWAY_ENDPOINT=" + peer.Server.URL, "IMAGE_GATEWAY_BEARER_TOKEN=" + peer.Key,
		"VIDEO_GATEWAY_ENDPOINT=" + peer.Server.URL, "VIDEO_GATEWAY_BEARER_TOKEN=" + peer.Key,
		"CORS_ALLOWED_ORIGINS=https://community.example", "ADMISSION_ALLOWED_ORIGINS=https://community.example", "ADMISSION_ENFORCE_ORIGIN=guarded",
	})
	client, url, stop := siteprocess.StartWithReadiness(t, binary, t.TempDir(), env, 200)
	defer stop()
	site := librarySite{client, url}
	db.seedVideo(t)
	if kind == "image" {
		checkGatewayImage(t, site, peer, db)
		return
	}
	if kind != "video" {
		t.Fatal("unknown gateway", kind)
	}
	status, h, raw, err := site.request(t.Context(), "POST", "/video/tus", nil, "reader", http.Header{"Upload-Length": {strconv.Itoa(len(mediapeer.Clip)) + "bytes"}, "Upload-Metadata": {"filename bGVnYWN5Lm1wNA=="}})
	location := h.Get("Location")
	if err != nil || status != 200 || string(raw) != "true" || !strings.HasPrefix(location, peer.Server.URL+"/tus/") {
		t.Fatal("legacy TUS grant", status, string(raw), err)
	}
	send := func(method string, off int, body []byte, want int) http.Header {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, location, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Tus-Resumable", "1.0.0")
		if method == "PATCH" {
			req.Header.Set("Upload-Offset", strconv.Itoa(off))
			req.Header.Set("Content-Type", "application/offset+octet-stream")
		}
		res, err := peer.Server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != want {
			t.Fatalf("%s offset %d: got %d want %d", method, off, res.StatusCode, want)
		}
		return res.Header
	}
	const first = 256
	if send("PATCH", 0, mediapeer.Clip[:first], 204).Get("Stream-Media-ID") != "" {
		t.Fatal("partial upload gained identity")
	}
	peer.Reopen(t)
	send("PATCH", 0, mediapeer.Clip[:first], 409)
	send("PATCH", first+1, nil, 409)
	if off := send("HEAD", 0, nil, 200).Get("Upload-Offset"); off != strconv.Itoa(first) {
		t.Fatal("reopened session offset", off)
	}
	send("PATCH", first, mediapeer.Clip, 413)
	done := send("PATCH", first, mediapeer.Clip[first:], 204)
	object, receipt := done.Get("Stream-Media-ID"), done.Get("X-Completion-Receipt")
	if object == "" || receipt == "" || done.Get("Upload-Offset") != strconv.Itoa(len(mediapeer.Clip)) {
		t.Fatal("missing completion")
	}
	// The pinned web client substitutes stream-media-id into its configured
	// template and submits that absolute MPD URL as the part link.
	playback := peer.Server.URL + "/" + object + "/manifest/video.mpd"
	profile, err := selection.OperationProfile(filepath.Join("..", ".."), engine, "verify-upload")
	if err != nil {
		t.Fatal(err)
	}
	source, err := testcheckout.ReadFile(profile)
	if err != nil {
		t.Fatal(err)
	}
	completion := buildCommandWithProfile(t, engine, "data-maintenance", "datamaintain", source, []string{"extensions/integrations/videogateway", "extensions/domains/library/assets/adapters/" + engine})
	run := func(value string, ok bool) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), completion)
		cmd.Env = slices.Concat(testcheckout.RuntimeEnv(), env, []string{"ASSET_COMPLETION_RECEIPT=" + value})
		raw, err := cmd.CombinedOutput()
		if (err == nil) != ok || bytes.Contains(raw, []byte(receipt)) {
			t.Fatalf("private verification success=%t: %v %s", ok, err, raw)
		}
	}
	run(receipt+"x", false)
	run(receipt, true)
	peer.Reopen(t)
	run(receipt, true)
	evidence := func() videofacts.State {
		return db.invoke(identityAction{Video: &videofacts.Request{Op: "upload-evidence", Receipt: &videofacts.ReceiptQuery{Version: fmt.Sprintf("%x", sha256.Sum256(mediapeer.Clip)), Bytes: len(mediapeer.Clip), Object: media.Fingerprint(object), Playback: media.Fingerprint(playback)}}}).Video
	}
	if actual := evidence(); actual.Confirmed != 1 || actual.References != 0 {
		t.Fatal("replayed evidence mismatch", actual)
	}
	if engine == "mongo" {
		db.library("allow-reference")
	}
	payload := map[string]any{"title": "gateway clip", "videoPart": []any{map[string]any{"id": 0, "videoPartTitle": "gateway part", "link": playback}}, "image": "historical-cover", "uploaderId": 1, "duration": 1, "videoCategory": "music", "copyright": "original", "originalAuthor": "Author", "originalLink": "source", "pushToFeed": true, "ensureOriginal": true, "videoTagList": []any{}}
	db.video("reject-stream-reference", 0)
	site.call(t, false, "POST", "/video/upload", payload, "reader")
	if actual := evidence(); actual.Confirmed != 1 || actual.References != 0 {
		t.Fatal("failed business association changed orphan", actual)
	}
	run(receipt, true)
	db.video("allow-stream-reference", 0)
	id := value[int64](t, site.call(t, true, "POST", "/video/upload", payload, "reader")["videoId"])
	if state := db.video("state", id); !state.Pending || state.Part != playback || state.PartSource != "pending" {
		t.Fatal("submission not linked to verified object", state)
	}
	release := videoRelease{s: site}
	release.review(t, id, false, true)
	if state := db.video("state", id); state.Pending || !state.Live || !upstream.has(id) {
		t.Fatal("approved video or projection missing", state)
	}
	maintenance := buildProductCommand(t, engine, "data-maintenance", "datamaintain", []string{"extensions/domains/library/assets/adapters/" + engine})
	audit, code := startMaintenance(t, maintenance, "retention", slices.Concat(db.VideoReader, []string{"MAINTENANCE_MODE=retention", "MAINTENANCE_REPORT=assets"})).wait(t)
	scanned := false
	for _, row := range audit.Retention {
		if row.Owner == "assets" && row.View == "videos" && row.Class == "scanned-slots" && row.Count >= 2 {
			scanned = true
		}
		if row.Owner == "assets" && row.View == "media-asset-reservations" && row.Class == "unknown" && row.Count != 0 {
			t.Fatal("verified reservation remained unknown", row)
		}
	}
	if code != 0 || !scanned {
		t.Fatal("approved media missing from read-only inventory", code, audit.Retention)
	}
	checkGatewayPlayback(t, playback, peer.Server.Client())
	peer.Advance(2 * time.Hour)
	send("HEAD", 0, nil, 403)
}
func checkGatewayImage(t *testing.T, site librarySite, p *mediapeer.Peer, db identityDatabase) {
	t.Helper()
	wire := site.call(t, true, "GET", "/user/avatar/preUpload", nil, "reader")
	name := value[string](t, wire["userAvatarFilename"])
	destination := value[string](t, wire["userAvatarUploadSignedUrl"])
	if !strings.HasPrefix(name, "avatar-1-") {
		t.Fatal(name)
	}
	contents, err := hex.DecodeString("89504e470d0a1a0a0000000d4948445200000001000000010804000000b51c0c020000000b4944415478da6364f80f00010501012718e3660000000049454e44ae426082")
	if err != nil {
		t.Fatal(err)
	}
	var data bytes.Buffer
	form := multipart.NewWriter(&data)
	part, err := form.CreateFormFile("file", "old-client.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = part.Write(contents); err != nil {
		t.Fatal(err)
	}
	if err = form.Close(); err != nil {
		t.Fatal(err)
	}
	for _, want := range []int{201, 409} {
		req, err := http.NewRequestWithContext(t.Context(), "POST", destination, bytes.NewReader(data.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", form.FormDataContentType())
		resp, err := p.Server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatal(resp.StatusCode)
		}
	}
	got, err := p.Image(name)
	if err != nil || !bytes.Equal(got, contents) {
		t.Fatal("original image bytes not stored", err)
	}
	site.call(t, true, "POST", "/user/update/info", map[string]any{"username": "ReaderNew", "avatar": name}, "reader")
	if st := db.library("state"); st.Avatar != name || st.Asset != media.Fingerprint(name) {
		t.Fatal("verified profile reference", st)
	}
}
func checkGatewayPlayback(t *testing.T, playback string, c *http.Client) {
	t.Helper()
	resp, err := c.Get(playback)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var mpd struct {
		Template struct {
			Init  string `xml:"initialization,attr"`
			Media string `xml:"media,attr"`
			First int    `xml:"startNumber,attr"`
		} `xml:"Period>AdaptationSet>Representation>SegmentTemplate"`
	}
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/dash+xml" || xml.NewDecoder(resp.Body).Decode(&mpd) != nil || mpd.Template.First < 1 || mpd.Template.Init == "" || !strings.Contains(mpd.Template.Media, "$Number$") {
		t.Fatal("invalid DASH manifest", resp.StatusCode)
	}
	var all []byte
	for _, name := range []string{mpd.Template.Init, strings.ReplaceAll(mpd.Template.Media, "$Number$", strconv.Itoa(mpd.Template.First))} {
		req, err := http.NewRequestWithContext(t.Context(), "GET", strings.TrimSuffix(playback, "video.mpd")+name, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Range", "bytes=0-")
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil || res.StatusCode != 206 || len(data) == 0 {
			t.Fatal("DASH range unavailable", name, res.StatusCode, err)
		}
		all = append(all, data...)
	}
	if !bytes.Equal(all, mediapeer.Clip) {
		t.Fatal("DASH segment bytes differ from uploaded clip")
	}
	// A decoder is optional for portable Go checkouts; the byte and range
	// assertions above always run. CI environments with FFmpeg also decode frames.
	if player, err := exec.LookPath("ffmpeg"); err == nil {
		ctx, stop := context.WithTimeout(t.Context(), 12*time.Second)
		defer stop()
		raw, err := exec.CommandContext(ctx, player, "-v", "error", "-i", playback, "-frames:v", "2", "-f", "framemd5", "-").CombinedOutput()
		if err != nil || bytes.Count(raw, []byte("\n0,")) != 2 {
			t.Fatal("DASH decoder did not play both uploaded frames", err, string(raw))
		}
		t.Log("decoded both uploaded frames through the historical MPD URL")
	}
}
