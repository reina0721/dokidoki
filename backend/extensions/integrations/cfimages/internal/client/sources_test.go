package client

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type reservationClock struct {
	now   time.Time
	reads int
}

type frozenTime struct{ moment time.Time }

func (f frozenTime) Now() time.Time { return f.moment }

func TestConcurrentIssuersKeepNamesDistinctAtOneMillisecond(t *testing.T) {
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		io.WriteString(w, `{"success":true,"result":{"uploadURL":"https://upload.example/issued"}}`)
	}))
	defer remote.Close()
	cfg := Settings{Endpoint: remote.URL, Token: "test-token"}
	fixed := frozenTime{time.UnixMilli(1700000000123)}
	const workers, each = 4, 8
	results := make(chan string, 2*workers*each)
	var all sync.WaitGroup
	for range 2 {
		images := NewWithSources(cfg, remote.Client(), nil, fixed, nil)
		for range workers {
			all.Add(1)
			go func() {
				defer all.Done()
				for range each {
					_, id, err := images.AvatarUpload(t.Context(), 9)
					if err != nil {
						t.Error(err)
						return
					}
					results <- id
				}
			}()
		}
	}
	all.Wait()
	close(results)
	seen := make(map[string]bool)
	for id := range results {
		nonce, ok := strings.CutPrefix(id, "avatar-9-")
		nonce, ends := strings.CutSuffix(nonce, "-1700000000123")
		digest, err := hex.DecodeString(nonce)
		if !ok || !ends || err != nil || len(digest) != 16 || seen[id] {
			t.Fatalf("invalid or repeated name: %q", id)
		}
		seen[id] = true
	}
	if len(seen) != cap(results) {
		t.Fatal("incomplete reservations", len(seen))
	}
}

func (c *reservationClock) Now() time.Time {
	c.reads++
	return c.now
}

type reservationGate struct{ completed []bool }

func (g *reservationGate) Begin(ctx context.Context) (context.Context, func(bool), error) {
	return ctx, func(failed bool) { g.completed = append(g.completed, failed) }, nil
}

func TestReservationUsesOneInstantAndCompleteNonce(t *testing.T) {
	clock := &reservationClock{now: time.Date(2025, 11, 2, 1, 55, 18, 237000000, time.FixedZone("local", -4*3600))}
	type form struct{ id, expiry string }
	forms := make(chan form, 4)
	remote := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1024); err != nil {
			t.Error(err)
			return
		}
		defer r.MultipartForm.RemoveAll()
		forms <- form{r.FormValue("id"), r.FormValue("expiry")}
		io.WriteString(w, `{"success":true,"result":{"uploadURL":"https://upload.example/issued"}}`)
	}))
	defer remote.Close()
	nonce := make([]byte, 63) // Three full nonces and one short read.
	for i := range nonce {
		nonce[i] = byte(i)
	}
	gate := &reservationGate{}
	images := NewWithSources(Settings{Endpoint: remote.URL, Token: "test-token"}, remote.Client(), gate, clock, bytes.NewReader(nonce))
	for i, tc := range []struct {
		prefix string
		issue  func(context.Context) (string, string, error)
	}{
		{"avatar--7", func(ctx context.Context) (string, string, error) { return images.AvatarUpload(ctx, -7) }},
		{"video-cover-0", func(ctx context.Context) (string, string, error) { return images.VideoCover(ctx, 0) }},
		{"feed-group-cover-viewer", func(ctx context.Context) (string, string, error) { return images.GroupCover(ctx, "viewer") }},
	} {
		issued, id, err := tc.issue(t.Context())
		want := fmt.Sprintf("%s-%s-%d", tc.prefix, hex.EncodeToString(nonce[16*i:16*(i+1)]), clock.now.UnixMilli())
		if err != nil || issued != "https://upload.example/issued" || id != want {
			t.Fatal(tc.prefix, issued, id, err)
		}
		wantExpiry := clock.now.UTC().Add(660 * time.Second).Format(time.RFC3339)
		if got := <-forms; got.id != want || got.expiry != wantExpiry {
			t.Fatal(tc.prefix, got)
		}
		clock.now = clock.now.Add(-time.Hour)
	}
	if u, id, err := images.VideoCover(t.Context(), 1); err != errUploadUnavailable || u != "" || id != "" {
		t.Fatal("partial entropy published a reservation", u, id, err)
	}
	if len(forms) != 0 || clock.reads != 4 || len(gate.completed) != 4 {
		t.Fatal("extra reservation or time read", len(forms), clock.reads, gate.completed)
	}
	for _, failed := range gate.completed {
		if failed {
			t.Fatal("local entropy charged as upstream failure")
		}
	}
}
