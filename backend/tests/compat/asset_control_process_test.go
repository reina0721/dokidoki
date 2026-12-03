package compat_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type mediaObservation struct {
	Code             int
	Body, Location   string
	RequestBytes     int64
	RSS, Heap, Total uint64
	GC               uint32
}

func controlProcess(t *testing.T, db, endpoint string) func(int64) mediaObservation {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	life, stop := context.WithTimeout(context.WithoutCancel(t.Context()), 2*time.Minute)
	t.Cleanup(stop)
	cmd := exec.CommandContext(life, exe, "-test.run=^TestMediaDirectDataPlaneCapacity$")
	cmd.Env = append(testcheckout.RuntimeEnv(), "MEDIA_CONTROL_DATABASE="+db, "MEDIA_CONTROL_ENDPOINT="+endpoint, "DOKIDOKI_TEST_MONGODB_URI="+os.Getenv("DOKIDOKI_TEST_MONGODB_URI"))
	command, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		command.Close()
		if err := cmd.Wait(); err != nil {
			t.Errorf("control process exited: %v", err)
		}
	})
	send, reply := json.NewEncoder(command), json.NewDecoder(output)
	return func(size int64) mediaObservation {
		t.Helper()
		if err := send.Encode(size); err != nil {
			t.Fatal(err)
		}
		var observed mediaObservation
		if err := reply.Decode(&observed); err != nil {
			t.Fatal(err)
		}
		return observed
	}
}

// The child contains the generated site, its production HTTP handler and Mongo client.
// The parent owns the uploader and its provider, so no payload buffer enters this process.
func serveMediaControl(t *testing.T, dbName string) {
	t.Helper()
	uri := os.Getenv("DOKIDOKI_TEST_MONGODB_URI")
	endpoint := os.Getenv("MEDIA_CONTROL_ENDPOINT")
	if dbName == "" || endpoint == "" || uri == "" {
		t.Fatal("incomplete media control child environment")
	}
	m, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.Disconnect(context.Background()) })
	site, closeSite := fixtures.OpenWithURI(t, "dev", m.Database(dbName), uri, map[string]string{"CF_STREAM_TUS_ENDPOINT_URL": endpoint + "/create", "CF_STREAM_TOKEN": "fixture"})
	defer closeSite()
	registry := prometheus.NewRegistry()
	registry.MustRegister(prometheus.NewProcessCollector(prometheus.ProcessCollectorOpts{}))
	read, write := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
	received := false
	for {
		var size int64
		if e := read.Decode(&size); e == io.EOF {
			if !received {
				t.Fatal("media control child received no requests")
			}
			return
		} else if e != nil {
			t.Fatal(e)
		}
		received = true
		var out mediaObservation
		if size >= 0 {
			req, e := http.NewRequestWithContext(t.Context(), "POST", site.URL+"/video/tus", http.NoBody)
			if e != nil {
				t.Fatal(e)
			}
			req.Header.Set("Cookie", "uid=6; token=demo")
			req.Header.Set("Upload-Length", strconv.FormatInt(size, 10))
			req.Header.Set("Upload-Metadata", "name c2FtcGxl")
			resp, e := site.Client().Do(req)
			if e != nil {
				t.Fatal(e)
			}
			b, e := io.ReadAll(resp.Body)
			resp.Body.Close()
			if e != nil {
				t.Fatal(e)
			}
			out.Code, out.Body, out.Location, out.RequestBytes = resp.StatusCode, string(b), resp.Header.Get("Location"), req.ContentLength
		}
		if size == -2 {
			runtime.GC()
		}
		families, e := registry.Gather()
		if e != nil {
			t.Fatal(e)
		}
		for _, f := range families {
			if f.GetName() == "process_resident_memory_bytes" && len(f.Metric) > 0 {
				out.RSS = uint64(f.Metric[0].GetGauge().GetValue())
			}
		}
		if out.RSS == 0 && (runtime.GOOS == "windows" || runtime.GOOS == "linux") {
			t.Fatal("missing control process resident-memory sample")
		}
		var stats runtime.MemStats
		runtime.ReadMemStats(&stats)
		out.Heap, out.Total, out.GC = stats.HeapAlloc, stats.TotalAlloc, stats.NumGC
		if e = write.Encode(out); e != nil {
			t.Fatal(e)
		}
	}
}
