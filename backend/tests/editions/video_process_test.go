package editions_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/reina0721/dokidoki/backend/tests/support/siteprocess"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"
)

func videoBarrierEdition(t *testing.T, dir string) {
	t.Helper()
	if err := testcheckout.Copy(filepath.Join(dir, "extensions", "system", "videobarrier"), filepath.Join("testdata", "video-barrier")); err != nil {
		t.Fatal(err)
	}
	edit := func(name string, f func(map[string]any)) {
		t.Helper()
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err = json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		f(m)
		raw, err = json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(name, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	edit(filepath.Join(dir, "extensions", "domains", "video", "videos", "extension.json"), func(m map[string]any) {
		n := 0
		for _, x := range m["units"].([]any) {
			u := x.(map[string]any)
			if u["id"] != "domains.videos.management-http" {
				continue
			}
			for _, y := range u["requires"].([]any) {
				e := y.(map[string]any)
				if e["name"] == "videos.publication" {
					e["name"] = "videobarrier.publication"
					n++
				}
			}
		}
		if n != 1 {
			t.Fatal("missing selected moderation edge", n)
		}
	})
	edit(filepath.Join(dir, "extensions", "catalog", "serverfull", "profile.json"), func(m map[string]any) {
		m["selected"] = append(m["selected"].([]any), "system.videobarrier.publication")
	})
}

type videoWorker struct {
	cmd  *exec.Cmd
	done chan struct{}
	exit error
	out  bytes.Buffer
}
type videoRelease struct {
	edition, server, worker, ops, maintenance string
	env                                       []string
	db                                        identityDatabase
	up                                        *videoProtocol
	images                                    *libraryMediaPeer
	p                                         siteprocess.Process
	s                                         librarySite
}

func (v *videoRelease) start(t *testing.T) {
	t.Helper()
	v.p = siteprocess.StartControlled(t, v.server, t.TempDir(), v.env, 200)
	v.s = librarySite{v.p.Client, v.p.URL}
}
func (v *videoRelease) runWorker(t *testing.T) *videoWorker {
	t.Helper()
	w := &videoWorker{cmd: exec.Command(v.worker), done: make(chan struct{})}
	w.cmd.Env = slices.Concat(testcheckout.RuntimeEnv(), v.env)
	w.cmd.Dir = t.TempDir()
	w.cmd.Stderr = &w.out
	testcheckout.ConfigureInterrupt(w.cmd)
	if err := w.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { w.exit = w.cmd.Wait(); close(w.done) }()
	t.Cleanup(func() {
		select {
		case <-w.done:
			return
		default:
			_ = w.cmd.Process.Kill()
			<-w.done
		}
	})
	return w
}
func (w *videoWorker) stop(t *testing.T, kill bool) {
	t.Helper()
	var err error
	if kill {
		err = w.cmd.Process.Kill()
	} else {
		err = testcheckout.Interrupt(w.cmd)
	}
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-w.done:
		if !kill && w.exit != nil {
			t.Fatal(w.exit, w.out.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("index worker did not exit")
	}
}
func (v *videoRelease) operator(t *testing.T, action string, id int64) wire {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, v.ops)
	cmd.Dir = t.TempDir()
	access := v.db.Writer
	if action == "status" || action == "manual" {
		access = v.db.VideoReader
	}
	cmd.Env = slices.Concat(testcheckout.RuntimeEnv(), access, []string{"VIDEO_INDEX_REPAIR_ACTION=" + action})
	if id > 0 {
		cmd.Env = append(cmd.Env, "VIDEO_INDEX_REPAIR_ID="+strconv.FormatInt(id, 10))
	}

	raw, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: %v %s", action, err, raw)
	}
	result := value[wire](t, raw)
	if string(result["action"]) != fmt.Sprintf("%q", action) {
		t.Fatal(result)
	}
	return result
}
func (v *videoRelease) recover(t *testing.T, id int64, public bool) {
	t.Helper()
	v.db.video("expire", id)
	w := v.runWorker(t)
	end := time.Now().Add(10 * time.Second)
	for {
		state := v.db.video("state", id)
		if state.Intent == "clean" && !state.Dirty && v.up.has(id) == public {
			break
		}
		select {
		case <-w.done:
			t.Fatalf("worker stopped early: %v %s", w.exit, w.out.String())
		default:
		}
		if time.Now().After(end) {
			t.Fatal("worker did not reconcile", id, state, v.up.has(id))
		}
		time.Sleep(20 * time.Millisecond)
	}
	w.stop(t, false)
}
