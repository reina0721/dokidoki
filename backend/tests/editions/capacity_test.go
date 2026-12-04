package editions_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/editions/testdata/communityfacts"
	"github.com/reina0721/dokidoki/backend/tests/support/siteprocess"
)

type listMeasurement struct {
	Rows, Samples                  int
	P95US, P99US                   int64
	ResponseSHA256                 string
	PoolCheckouts, CheckoutSeconds float64
	GCSamples, GCPeakMiB           int
}

var gcHeap = regexp.MustCompile("(?m)^gc [0-9]+ @[^\n]*? ([0-9]+)->([0-9]+)->([0-9]+) MB,")

func gcWindow(t *testing.T, path string, start int64) (end int64, samples, peak int) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	end, err = f.Seek(0, io.SeekEnd)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(io.NewSectionReader(f, start, end-start))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range gcHeap.FindAllSubmatch(raw, -1) {
		samples++
		for _, field := range m[1:] {
			n, err := strconv.Atoi(string(field))
			if err != nil {
				t.Fatal(err)
			}
			peak = max(peak, n)
		}
	}
	return
}

type checkoutSample struct{ count, seconds, active float64 }

func readCheckouts(t *testing.T, endpoint string) checkoutSample {
	t.Helper()
	client := http.Client{Timeout: 3 * time.Second}
	req, err := http.NewRequestWithContext(t.Context(), "GET", endpoint, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != 200 {
		t.Fatal("scrape", res.StatusCode, err)
	}
	var out checkoutSample
	want := map[string]*float64{
		`dokidoki_operation_duration_v2_seconds_count{operation="checkout",signal="storage.pool.acquire"}`: &out.count,
		`dokidoki_operation_duration_v2_seconds_sum{operation="checkout",signal="storage.pool.acquire"}`:   &out.seconds,
		`dokidoki_operations_in_flight_v2{signal="storage.pool.acquire"}`:                                  &out.active,
	}
	for line := range strings.SplitSeq(string(b), "\n") {
		key, value, _ := strings.Cut(line, " ")
		if dest := want[key]; dest != nil {
			*dest, err = strconv.ParseFloat(value, 64)
			if err != nil {
				t.Fatal(err)
			}
			delete(want, key)
		}
	}
	if len(want) != 0 || out.active != 0 {
		t.Fatal("missing pool series or outstanding checkout", len(want), out)
	}
	return out
}

func verifyListCapacity(t *testing.T, edition string) {
	binary := buildProductCommand(t, edition, "server", "serverfull", []string{"extensions/domains/community/blocking/adapters/" + edition})
	db := identityStorage(t, edition)
	sock, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := sock.Addr().String()
	if err = sock.Close(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	gc, err := os.Create(filepath.Join(dir, "gc.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer gc.Close()
	settings := slices.Concat(db.Writer, []string{"TELEMETRY_METRICS_LISTEN=" + addr, "GODEBUG=gctrace=1", "GOGC=50", "CORS_ALLOWED_ORIGINS=https://community.example"})
	proc := siteprocess.StartWithDiagnostics(t, binary, dir, settings, http.StatusOK, gc)
	db.group("seed-identities", "")
	db.group("capacity", "")
	site := communitySite{proc.Client, proc.URL}
	scrape := "http://" + addr + "/metrics"
	var windows []listMeasurement
	for _, size := range []int{1, 20, communityfacts.CapacityRows} {
		path := fmt.Sprintf("/block/list?type=keyword&page=1&pageSize=%d", size)
		// The deployed pageSize limit is 100. Page zero selects the complete list.
		if size == communityfacts.CapacityRows {
			path = "/block/list?type=keyword&page=0"
		}
		warm := site.call(t, true, "GET", path, nil, "reader")
		var rows []struct {
			ID             string `json:"_id"`
			Value, Type    string
			CreateDateTime int
		}
		if err = json.Unmarshal(warm.Result, &rows); err != nil || warm.BlocklistCount == nil || *warm.BlocklistCount != communityfacts.CapacityRows || len(rows) != size {
			t.Fatalf("window %d returned %d rows: %v", size, len(rows), err)
		}
		for i, row := range rows {
			ordinal := communityfacts.CapacityRows - i
			value := communityfacts.CapacityValue(ordinal)
			if row.ID != value || row.Value != value || row.Type != "keyword" || row.CreateDateTime != ordinal {
				t.Fatalf("row %d changed: %+v", i, row)
			}
		}
		digest := sha256.Sum256(warm.Result)
		startPool := readCheckouts(t, scrape)
		start, _, _ := gcWindow(t, gc.Name(), 0)
		const samples = 100
		us := make([]int64, samples)
		for i := range us {
			started := time.Now()
			got := site.call(t, true, "GET", path, nil, "reader")
			us[i] = time.Since(started).Microseconds()
			if got.BlocklistCount == nil || *got.BlocklistCount != communityfacts.CapacityRows || sha256.Sum256(got.Result) != digest {
				t.Fatal("window changed between samples")
			}
		}
		_, n, peak := gcWindow(t, gc.Name(), start)
		endPool := readCheckouts(t, scrape)
		if endPool.count <= startPool.count || endPool.seconds < startPool.seconds {
			t.Fatal("pool acquisition was not observed", startPool, endPool)
		}
		slices.Sort(us)
		windows = append(windows, listMeasurement{Rows: size, Samples: samples, P95US: us[94], P99US: us[98], ResponseSHA256: fmt.Sprintf("%x", digest), PoolCheckouts: endPool.count - startPool.count, CheckoutSeconds: endPool.seconds - startPool.seconds, GCSamples: n, GCPeakMiB: peak})
	}
	proc.Stop()
	_, events, peak := gcWindow(t, gc.Name(), 0)
	if events == 0 || peak < 1 {
		t.Fatal("child Go runtime produced no heap samples")
	}
	report := struct {
		Edition, Route, HeapSource                   string
		SeedRows, ProcessGCSamples, ProcessGCPeakMiB int
		Drained                                      bool
		Windows                                      []listMeasurement
	}{edition, "GET /block/list", "child GODEBUG=gctrace=1, GOGC=50; largest GC-reported heap in MiB (sampled)", communityfacts.CapacityRows, events, peak, !t.Failed(), windows}
	b, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s", b)
	if dest := os.Getenv("DOKIDOKI_EDITION_EVIDENCE"); dest != "" {
		if err = os.WriteFile(filepath.Join(dest, edition+"-list-capacity.json"), append(b, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
