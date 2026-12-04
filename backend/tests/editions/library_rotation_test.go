package editions_test

import (
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/tests/support/siteprocess"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func voteBarrierEdition(t *testing.T, dir string) {
	t.Helper()
	if err := testcheckout.Copy(filepath.Join(dir, "extensions", "system", "votebarrier"), filepath.Join("testdata", "vote-barrier")); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(dir, "extensions", "domains", "video", "votes", "extension.json")
	read := func(p string) map[string]any {
		t.Helper()
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var child map[string]any
		if err = json.Unmarshal(raw, &child); err != nil {
			t.Fatal(err)
		}
		return child
	}
	write := func(p string, m map[string]any) {
		t.Helper()
		raw, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(p, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	m := read(manifest)
	var changed int
	for _, raw := range m["units"].([]any) {
		unit := raw.(map[string]any)
		if unit["id"] == "domains.votes.write-store" {
			for _, edge := range unit["requires"].([]any) {
				req := edge.(map[string]any)
				if req["name"] == "accounts.session-lock" && req["to"] == "in.SessionLock" {
					req["name"] = "votebarrier.session-lock"
					changed++
				}
			}
		}
	}
	if changed != 1 {
		t.Fatal("vote writer lock edge count", changed)
	}
	write(manifest, m)
	profile := filepath.Join(dir, "extensions", "catalog", "serverfull", "profile.json")
	p := read(profile)
	p["selected"] = append(p["selected"].([]any), "system.votebarrier.lock")
	write(profile, p)
}
func TestLibraryVoteSessionRotation(t *testing.T) {
	for _, edition := range []string{"sqlite", "mongo"} {
		t.Run(edition, func(t *testing.T) {
			bin := buildEditionCommand(t, edition, "server", "serverfull", filepath.Join("testdata", edition, "library-server.json"), []string{"extensions/system/votebarrier", "extensions/domains/video/votes/adapters/" + edition}, voteBarrierEdition)
			entered := make(chan struct{}, 1)
			release := make(chan struct{})
			done := false
			peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				select {
				case entered <- struct{}{}:
				default:
				}
				select {
				case <-release:
					w.WriteHeader(204)
				case <-r.Context().Done():
				}
			}))
			defer peer.Close()
			defer func() {
				if !done {
					close(release)
				}
			}()
			db := identityStorage(t, edition)
			env := slices.Concat(db.Writer, []string{"VOTE_TEST_BARRIER=" + peer.URL, "CORS_ALLOWED_ORIGINS=https://community.example", "ADMISSION_ALLOWED_ORIGINS=https://community.example", "ADMISSION_ENFORCE_ORIGIN=guarded"})
			client, url, stop := siteprocess.StartWithReadiness(t, bin, t.TempDir(), env, 200)
			s := librarySite{client, url}
			db.group("seed", "")
			db.library("seed")
			response := make(chan string, 1)
			go func() {
				_, _, raw, err := s.request(t.Context(), "POST", "/video/upvote", map[string]int{"videoId": 57}, "reader", nil)
				if err != nil {
					response <- err.Error()
					return
				}
				response <- string(raw)
			}()
			select {
			case <-entered:
			case early := <-response:
				t.Fatal("preflight rejected before actual session lock", early)
			case <-time.After(5 * time.Second):
				t.Fatal("vote never reached transaction lock")
			}
			db.library("rotate")
			close(release)
			done = true
			select {
			case raw := <-response:
				var result struct {
					Success bool
					Message string
				}
				if json.Unmarshal([]byte(raw), &result) != nil || result.Success || result.Message != "视频点赞失败，用户校验未通过" {
					t.Fatal("inner vote session validation", raw)
				}
			case <-time.After(8 * time.Second):
				t.Fatal("rotation did not release voter")
			}
			s.call(t, false, "POST", "/video/upvote", map[string]int{"videoId": 57}, "reader")
			select {
			case <-entered:
				t.Fatal("a request started after rotation reached the inner lock")
			default:
			}
			for _, v := range db.library("state").Votes {
				if v.Video == 57 {
					t.Fatal("stale session persisted a vote", v)
				}
			}
			stop()
		})
	}
}
