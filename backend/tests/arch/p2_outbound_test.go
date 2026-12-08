package arch_test

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"io"
	"log"
	"maps"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/kernel/host"

	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

type outboundObservation struct {
	Method, Path                                                            string
	TLS, Authorized, Multipart, ValidExpiry, ValidID, TusHeaders, Cancelled bool
}
type outboundRun struct {
	Scenario                      string
	Binding                       map[string]map[string]string
	Resources                     []host.ResourceRecord
	RecorderCalls, RecorderCloses int
}
type outboundSide struct {
	Owner                   string
	Runs                    []outboundRun
	ConsumerSHA256          map[string]string
	Calls                   []outboundObservation
	IndexCalls              []string
	Selected                []string
	ServerfullSelected      []string
	ProbeCatalogSHA256      string
	ServerfullBindings      map[string]map[string]string
	ServerfullRoutes        []string
	ServerfullCatalogSHA256 string
	ExecutableSHA256        string
}

func untrustedTLS(t *testing.T) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(77), Subject: pkix.Name{CommonName: "isolated fixture"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("accepted an untrusted certificate") }))
	s.Config.ErrorLog = log.New(io.Discard, "", 0)
	s.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS12}
	s.StartTLS()
	t.Cleanup(s.Close)
	return s.URL
}

func runProtocol(t *testing.T, f *archiveFixture, owner string) outboundSide {
	t.Helper()
	var calls []outboundObservation
	var indexCalls []string
	indexed := false
	var mu sync.Mutex
	cancelled := make(chan string, 2)
	idPattern := regexp.MustCompile("^avatar-17-[a-f0-9]{32}-[0-9]{13}$")
	peer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if strings.HasPrefix(path, "/es/") {
			mu.Lock()
			defer mu.Unlock()
			indexCalls = append(indexCalls, r.Method+" "+path)
			u, p, ok := r.BasicAuth()
			if !ok || u != "index" || p != "synthetic" || r.TLS == nil {
				t.Error("ES TLS or credentials changed")
			}
			var body map[string]any
			if r.Method != "GET" {
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
					return
				}
			}
			switch path {
			case "/es/_resolve/index/search-*-video-elasticsearch":
				if r.Method != "GET" || r.URL.Query().Get("allow_no_indices") != "true" {
					t.Error("incorrect metadata request")
				}
				io.WriteString(w, `{"aliases":[{"name":"matrix-video"}]}`)
			case "/es/matrix-video/_search":
				want := map[string]any{
					"_source": []any{"videoId"}, "size": float64(200),
					"query": map[string]any{"simple_query_string": map[string]any{
						"query": "matrix", "default_operator": "and",
						"fields": []any{"title^3", "videoTagList^2", "description"},
					}},
				}
				if r.Method != "POST" || !reflect.DeepEqual(want, body) {
					t.Error("incorrect ES query", body)
				}
				if indexed {
					io.WriteString(w, `{"hits":{"hits":[{"_source":{"videoId":17}},{"_source":{"videoId":17}}]}}`)
				} else {
					io.WriteString(w, `{"hits":{"hits":[]}}`)
				}
			case "/es/matrix-video/_doc/17":
				if r.Method != "PUT" || r.URL.Query().Get("refresh") != "true" || body["videoId"] != float64(17) || body["title"] != "matrix" {
					t.Error("incorrect synchronous put")
				}
				indexed = true
				io.WriteString(w, `{"result":"created"}`)
			case "/es/matrix-video/_delete_by_query":
				if r.Method != "POST" || r.URL.Query().Get("refresh") != "true" || !reflect.DeepEqual(body, map[string]any{"query": map[string]any{"term": map[string]any{"videoId": float64(17)}}}) {
					t.Error("incorrect synchronous delete")
				}
				indexed = false
				io.WriteString(w, `{"deleted":1,"timed_out":false,"failures":[]}`)
			default:
				t.Error("unexpected ES target", path)
				http.NotFound(w, r)
			}
			return
		}
		obs := outboundObservation{Method: r.Method, Path: path, TLS: r.TLS != nil, Authorized: r.Header.Get("Authorization") == "Bearer synthetic"}
		if strings.HasPrefix(path, "/images/") {
			obs.Multipart = r.ParseMultipartForm(32<<10) == nil
			if r.MultipartForm != nil {
				defer r.MultipartForm.RemoveAll()
			}
			obs.ValidID = idPattern.MatchString(r.FormValue("id"))
			expiry, err := time.Parse(time.RFC3339, r.FormValue("expiry"))
			remaining := time.Until(expiry)
			obs.ValidExpiry = err == nil && remaining > 650*time.Second && remaining <= 660*time.Second
		} else {
			obs.TusHeaders = r.Header.Get("Tus-Resumable") == "1.0.0" && r.Header.Get("Upload-Length") == "8" && r.Header.Get("Upload-Metadata") == "name ZmlsZQ==" && r.ContentLength == 0
		}
		if strings.HasSuffix(path, "/slow") {
			select {
			case <-r.Context().Done():
				obs.Cancelled = true
			case <-time.After(6 * time.Second):
			}
		} else if strings.HasSuffix(path, "/refused") {
			w.WriteHeader(http.StatusForbidden)
		} else if strings.HasPrefix(path, "/images/") {
			json.NewEncoder(w).Encode(map[string]any{"success": true, "result": map[string]string{"uploadURL": "https://" + r.Host + "/direct"}})
		} else {
			w.Header().Set("Location", "https://"+r.Host+"/upload")
			w.WriteHeader(http.StatusCreated)
		}
		mu.Lock()
		calls = append(calls, obs)
		mu.Unlock()
		if obs.Cancelled {
			cancelled <- path
		}
	}))
	defer peer.Close()
	ca := filepath.Join(f.binDir, "upstream-cert.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: peer.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	exe := f.binary("protocolprobe")
	side := outboundSide{Owner: owner, ExecutableSHA256: archiveHashes(t, f.binDir, func(p string) bool { return p == filepath.Base(exe) })[filepath.Base(exe)]}
	untrusted := untrustedTLS(t)
	for _, mode := range []string{"success", "refused", "slow", "untrusted-tls"} {
		cmd := isolatedCommand(t, f.dir, exe)
		cmd.Env = []string{"SystemRoot=" + os.Getenv("SystemRoot"), "LOCAL_UPSTREAM=" + peer.URL, "UPSTREAM_TEST_CA=" + ca, "UNTRUSTED_UPSTREAM=" + untrusted, "MEDIA_SCENARIO=" + mode}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %s: %v\n%s", owner, mode, err, out)
		}
		f.data.Commands = append(f.data.Commands, archiveCommand{Step: "run protocolprobe " + mode + " with " + owner, Exit: 0})
		run := outboundRun{Scenario: mode}
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			switch {
			case strings.HasPrefix(line, "{"):
				if err := json.Unmarshal([]byte(line), &run.Binding); err != nil {
					t.Fatal(err)
				}
			case strings.HasPrefix(line, "["):
				if err := json.Unmarshal([]byte(line), &run.Resources); err != nil {
					t.Fatal(err)
				}
			case strings.HasPrefix(line, "record "):
				run.RecorderCalls++
			case line == "record-close":
				run.RecorderCloses++
			}
		}
		for _, id := range []string{"integrations.protocolprobe.run", "integrations.imageupload.sign", "integrations.videoupload.create", "integrations.videosearch.index"} {
			if run.Binding[id]["outboundhttp.client@1"] != owner {
				t.Fatalf("%s: wrong transport binding: %v", id, run.Binding)
			}
		}
		caller := run.Binding["integrations.protocolprobe.run"]
		if caller["media.image-upload@1"] != "integrations.imageupload.sign" || caller["media.resumable-upload@2"] != "integrations.videoupload.create" || caller["video-search.candidates@1"] != "integrations.videosearch.index" || caller["video-search.projection@1"] != "integrations.videosearch.index" {
			t.Fatal("missing actual media owners", caller)
		}
		transportResource := "idle HTTP connections"
		if owner == "system.recorder.client" {
			transportResource = "recording transport"
		}
		wantResources := []host.ResourceRecord{
			{Owner: owner, Node: owner, Phase: "Init", Name: transportResource, Status: "released", Sequence: 1},
			{Owner: "integrations.videosearch.index", Node: "integrations.videosearch.index", Phase: "Init", Name: "video index discovery", Status: "released", Sequence: 2},
		}
		if !slices.Equal(run.Resources, wantResources) {
			t.Fatal("incorrect release ledger", run.Resources)
		}
		expected := 2
		if mode == "success" {
			expected += 6
		}
		if mode == "untrusted-tls" {
			expected = 1
		}
		if owner == "system.recorder.client" && (run.RecorderCloses != 1 || run.RecorderCalls != expected) {
			t.Fatalf("recorder: %+v", run)
		}
		if !bytes.Contains(out, []byte("observed "+mode)) {
			t.Fatalf("missing response %s", mode)
		}
		side.Runs = append(side.Runs, run)
	}
	for range 2 {
		select {
		case <-cancelled:
		case <-time.After(4 * time.Second):
			t.Fatal("peer did not see cancellation")
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(calls) != 6 {
		t.Fatal("upstream call count", len(calls))
	}
	for i, c := range calls {
		kind := "images"
		if i%2 == 1 {
			kind = "stream"
		}
		want := "/" + kind + "/" + []string{"success", "refused", "slow"}[i/2]
		if c.Path != want || c.Method != "POST" || !c.TLS || !c.Authorized || c.Cancelled != (i >= 4) {
			t.Fatalf("wrong protocol call %+v", c)
		}
		if kind == "images" && !(c.Multipart && c.ValidExpiry && c.ValidID) || kind == "stream" && !c.TusHeaders {
			t.Fatalf("wrong protocol fields %+v", c)
		}
	}
	side.IndexCalls = slices.Clone(indexCalls)
	wantIndex := []string{"GET /es/_resolve/index/search-*-video-elasticsearch", "POST /es/matrix-video/_search", "PUT /es/matrix-video/_doc/17", "POST /es/matrix-video/_search", "POST /es/matrix-video/_delete_by_query", "POST /es/matrix-video/_search"}
	if indexed || !slices.Equal(wantIndex, indexCalls) {
		t.Fatalf("wrong final index or command order: %v", indexCalls)
	}
	side.Calls = slices.Clone(calls)
	return side
}

func exerciseServerfullMedia(t *testing.T, f *archiveFixture, original []byte, side *outboundSide) {
	t.Helper()
	var profile spi.Profile
	if err := json.Unmarshal(original, &profile); err != nil {
		t.Fatal(err)
	}
	baseline := slices.Index(profile.Selected, "system.outboundhttp.client")
	if baseline < 0 {
		t.Fatal("serverfull missing production transport")
	}
	profile.Selected[baseline] = side.Owner
	slices.Sort(profile.Selected)
	side.ServerfullSelected = slices.Clone(profile.Selected)
	data, err := json.MarshalIndent(profile, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(f.dir, "extensions/catalog/serverfull/profile.json")
	if err = os.WriteFile(file, append(data, '\n'), 0644); err != nil {
		t.Fatal(err)
	}
	f.catalog("generate", "serverfull", 0)
	f.catalog("check", "serverfull", 0)
	side.ServerfullCatalogSHA256 = f.compiledCatalogDigest("serverfull")
	f.command("build server with "+side.Owner, "go", []string{"build", "-p=3", "-mod=readonly", "-o", filepath.Join(f.binDir, exeName("server")), "./cmd/server"}, 0)
	out := f.databaseTest("serverfull media routes with "+side.Owner, "mediafull")
	if !bytes.Contains(out, []byte("--- PASS: TestServerfullMediaRoutes ")) || bytes.Contains(out, []byte("--- SKIP:")) {
		t.Fatal("serverfull route assertions did not execute")
	}
	for _, line := range strings.Split(string(out), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "media-bindings "); ok {
			if err := json.Unmarshal([]byte(v), &side.ServerfullBindings); err != nil {
				t.Fatal(err)
			}
		}
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "media-routes "); ok {
			side.ServerfullRoutes = strings.Split(v, ",")
		}
	}
	for _, owner := range []string{"integrations.imageupload.sign", "integrations.videoupload.create", "integrations.videosearch.index"} {
		if side.ServerfullBindings[owner]["outboundhttp.client@1"] != side.Owner {
			t.Fatal("site binding mismatch", owner, side.ServerfullBindings)
		}
	}
	if len(side.ServerfullRoutes) != 5 {
		t.Fatal("missing real site route observations")
	}
}

func TestPlatformSubstituteOutbound(t *testing.T) {
	f := platformCheckout(t, "matrix5-native-outbound")
	fixture := filepath.Join(f.root, "tests/arch/testdata/outbound")
	if err := testcheckout.Copy(f.dir, fixture); err != nil {
		t.Fatal(err)
	}
	profileDir := filepath.Join(f.dir, "extensions/catalog/probe")
	if err := os.MkdirAll(profileDir, 0755); err != nil {
		t.Fatal(err)
	}
	profile := func(providers ...string) {
		p := spi.Profile{Format: 1, ID: "probe", Selected: append(slices.Clone(providers), "integrations.imageupload.sign", "integrations.videoupload.create", "integrations.videosearch.index", "integrations.protocolprobe.run", "system.probeschemas.collect")}
		b, err := json.MarshalIndent(p, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(profileDir, "profile.json"), b, 0644); err != nil {
			t.Fatal(err)
		}
	}
	consumers := func() map[string]string {
		result := map[string]string{}
		for _, rel := range []string{"extensions/integrations/imageupload", "extensions/integrations/videoupload", "extensions/integrations/videosearch", "extensions/domains/identity/avatars", "extensions/domains/library/assets", "extensions/domains/community/feedgroups", "extensions/domains/video/videos", "contracts", "extensions/integrations/protocolprobe", "extensions/system/probeschemas", "cmd/protocolprobe", "tests/mediafull"} {
			for path, sum := range archiveHashes(t, filepath.Join(f.dir, rel), func(string) bool { return true }) {
				result[rel+"/"+path] = sum
			}
		}
		return result
	}
	original, err := os.ReadFile(filepath.Join(f.dir, "extensions/catalog/serverfull/profile.json"))
	if err != nil {
		t.Fatal(err)
	}
	fixed := consumers()
	f.startCold()
	var sides []outboundSide
	for _, owner := range []string{"system.outboundhttp.client", "system.recorder.client"} {
		profile(owner)
		// The probe collects adapter schemas without a control store.
		// Optional dependency gates must remain outside this profile.
		f.catalog("generate", "probe", 0)
		f.catalog("check", "probe", 0)
		deps := f.command("compiled protocol probe dependencies", "go", []string{"list", "-deps", "./cmd/protocolprobe"}, 0)
		for _, dep := range strings.Fields(string(deps)) {
			if under(dep, "github.com/sony/gobreaker/v2") || under(dep, product+"/extensions/system/dependency") {
				t.Fatal("unselected dependency controls entered the client profile", dep)
			}
		}
		side := runProtocol(t, f, owner)
		var probeProfile spi.Profile
		data, err := os.ReadFile(filepath.Join(profileDir, "profile.json"))
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(data, &probeProfile); err != nil {
			t.Fatal(err)
		}
		side.Selected = probeProfile.Selected
		side.ProbeCatalogSHA256 = f.compiledCatalogDigest("probe")
		exerciseServerfullMedia(t, f, original, &side)
		side.ConsumerSHA256 = consumers()
		if !maps.Equal(fixed, side.ConsumerSHA256) {
			t.Fatal("source changed across configurations")
		}
		sides = append(sides, side)
	}
	normalize := func(units []string, owner string) []string {
		a := slices.Clone(units)
		i := slices.Index(a, owner)
		if i < 0 {
			t.Fatal("provider not in selection", owner)
		}
		a[i] = "<selected transport>"
		slices.Sort(a)
		return a
	}
	if !slices.Equal(normalize(sides[0].Selected, sides[0].Owner), normalize(sides[1].Selected, sides[1].Owner)) ||
		!slices.Equal(normalize(sides[0].ServerfullSelected, sides[0].Owner), normalize(sides[1].ServerfullSelected, sides[1].Owner)) {
		t.Fatal("a selection other than the outbound provider changed")
	}
	if !slices.Equal(sides[0].Calls, sides[1].Calls) || !slices.Equal(sides[0].IndexCalls, sides[1].IndexCalls) || !slices.Equal(sides[0].ServerfullRoutes, sides[1].ServerfullRoutes) {
		t.Fatal("observable protocol changed")
	}
	profile("system.outboundhttp.client", "system.recorder.client")
	f.catalog("generate", "probe", 0)
	diag := f.catalog("check", "probe", 1)
	if !strings.Contains(diag, "outboundhttp.client@1") || !strings.Contains(diag, "system.recorder.client") || !strings.Contains(diag, "system.outboundhttp.client") || !strings.Contains(diag, "integrations.imageupload.sign") {
		t.Fatal(diag)
	}
	writeMatrixEvidence(t, f.data.Case, struct {
		Commands            []archiveCommand
		ColdCache           bool
		AmbiguityDiagnostic string
		Runs                []outboundSide
	}{f.data.Commands, f.data.ColdCacheInitiallyEmpty, strings.TrimSpace(diag), sides})
}
