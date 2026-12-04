package compat_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
)

func TestServerfullSearchObservation(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	const trace = "1234567890abcdef1234567890abcdef"
	const parent = "1111222233334444"
	const marker = "private-search-fixture"
	type span struct{ TraceID, ParentID, ID, Name string }
	var mu sync.Mutex
	var spans []span
	zipkin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api/v2/spans" || r.Header.Get("traceparent") != "" {
			t.Error("unexpected trace export request")
		}
		raw, err := io.ReadAll(r.Body)
		var batch []span
		if err != nil || bytes.Contains(raw, []byte(marker)) || json.Unmarshal(raw, &batch) != nil {
			t.Error("invalid or sensitive trace export")
		}
		mu.Lock()
		spans = append(spans, batch...)
		mu.Unlock()
		w.WriteHeader(http.StatusAccepted)
	}))
	defer zipkin.Close()
	headers := make(chan string, 1)
	search := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var query struct {
			Query struct {
				Term struct {
					Keyword string `json:"query"`
				} `json:"query_string"`
			} `json:"query"`
		}
		if r.Method != "POST" || r.URL.Path != "/videos/_search" || json.NewDecoder(r.Body).Decode(&query) != nil || query.Query.Term.Keyword != marker {
			t.Error("unexpected search wire request")
		}
		if r.Header.Get("Baggage") != "" || r.Header.Get("Tracestate") != "" {
			t.Error("private propagation headers reached the dependency")
		}
		select {
		case headers <- r.Header.Get("Traceparent"):
		default:
			t.Error("duplicate search")
		}
		_, _ = io.WriteString(w, `{"hits":{"hits":[]}}`)
	}))
	defer search.Close()
	socket, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	control := socket.Addr().String()
	if err := socket.Close(); err != nil {
		t.Fatal(err)
	}
	server, shutdown := fixtures.Open(t, "dev", db, map[string]string{
		"ELASTICSEARCH_CLUSTER_HOST": search.URL, "ELASTICSEARCH_ADMIN_USERNAME": "index", "ELASTICSEARCH_ADMIN_PASSWORD": marker, "ELASTICSEARCH_VIDEO_INDEX": "videos",
		"TELEMETRY_ZIPKIN_URL": zipkin.URL + "/api/v2/spans", "TELEMETRY_METRICS_LISTEN": control,
		"TELEMETRY_TRACE_SAMPLE_RATIO": "1", "TELEMETRY_TRACE_ORIGINS": search.URL, "TELEMETRY_TRUSTED_PEERS": "127.0.0.0/8",
	})
	stop := sync.OnceFunc(shutdown)
	defer stop()
	get := func(url, traceID string, status int) string {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("traceparent", "00-"+traceID+"-"+parent+"-01")
		req.Header.Set("Baggage", "secret="+marker)
		req.Header.Set("Tracestate", "tenant="+marker)
		res, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != status {
			t.Fatal("unexpected HTTP status/read failure", res.StatusCode, err)
		}
		return string(b)
	}
	publicTrace := strings.Repeat("2", 32)
	probeTrace := strings.Repeat("3", 32)
	get(server.URL+"/metrics", publicTrace, 404)
	if got := get(server.URL+"/readyz", probeTrace, 200); strings.TrimSpace(got) != `{"status":"ready"}` {
		t.Fatal("readiness response changed")
	}
	raw := get(server.URL+"/video/search?keyword="+marker, trace, 200)
	var reply map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &reply); err != nil || len(reply) != 4 || string(reply["success"]) != "true" ||
		string(reply["videosCount"]) != "0" || string(reply["videos"]) != "[]" || string(reply["message"]) != `"使用关键字搜索视频成功，但搜索结果为空"` {
		t.Fatal("successful search wire changed")
	}
	var propagated string
	select {
	case propagated = <-headers:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	scrape := "http://" + control + "/metrics"
	for range 2 {
		text := get(scrape, trace, 200)
		if strings.Contains(text, marker) || strings.Contains(text, trace) {
			t.Fatal("sensitive or per-request metric dimensions")
		}
		for line := range strings.SplitSeq(text, "\n") {
			if !strings.Contains(line, `operation="video.index"`) {
				continue
			}
			if !(strings.HasPrefix(line, "dokidoki_observations_v2_total{") || strings.HasPrefix(line, "dokidoki_operation_duration_v2_seconds_")) || !strings.Contains(line, `signal="dependency.gate"`) {
				t.Fatal("unexpected video.index series outside the v2 dependency gate")
			}
		}
		for _, line := range []string{
			`dokidoki_observations_v2_total{operation="video.index",outcome="ok",signal="dependency.gate"} 1`,
			`dokidoki_operation_duration_v2_seconds_count{operation="video.index",signal="dependency.gate"} 1`,
			`dokidoki_observations_total{operation="elasticvideo",outcome="ok",signal="dependency.gate"} 1`,
			`dokidoki_observations_total{operation="request",outcome="success",signal="http.client"} 1`,
			`dokidoki_observations_total{operation="GET",outcome="ok",signal="http.server"} 1`,
			`dokidoki_observations_total{operation="probe",outcome="completed",signal="http.server"} 1`,
			`dokidoki_operation_duration_seconds_count{operation="request",signal="http.client"} 1`,
			`dokidoki_operations_in_flight{signal="http.client"} 0`,
		} {
			if !strings.Contains(text, line+"\n") {
				t.Fatalf("missing exact metric %s", line)
			}
		}
	}
	stop()
	mu.Lock()
	defer mu.Unlock()
	var serverID, clientID, dependencyParent string
	for _, s := range spans {
		switch {
		case s.TraceID == trace && s.Name == "http.server" && s.ParentID == parent:
			serverID = s.ID
		case s.TraceID == trace && s.Name == "http.client":
			clientID, dependencyParent = s.ID, s.ParentID
		case s.TraceID == publicTrace && s.Name == "http.server":
		default:
			t.Fatal("unexpected probe or exporter span", s.Name)
		}
	}
	if len(spans) != 3 || serverID == "" || clientID == "" || dependencyParent != serverID || propagated != "00-"+trace+"-"+clientID+"-01" {
		t.Fatal("inbound, search and outbound trace did not close on shutdown")
	}
}
