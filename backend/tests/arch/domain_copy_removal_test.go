package arch_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
)

// The HTTP and mail leaves own frozen wire fragments. Assets has no route or public copy;
// its transaction diagnostic is an independent positive control for physical removal.
var domainCopyMarkers = map[string]string{
	"assets":         "media signing requires its own committed reservation",
	"blocking":       "获取黑名单失败，查询数据失败",
	"feed":           "获取动态内容失败，参数不合法",
	"feedgroups":     "失败，更新的动态列表不存在或者不是由当前用户创建",
	"relationships":  "获取关注统计失败，查询数据失败",
	"accounts":       "修改密码失败，用户验证未通过！",
	"avatars":        "上传失败，无法获取上传权限",
	"invitations":    "检查邀请码可用性失败，参数不合法",
	"profiles":       "更新用户数据时失败，非法用户！",
	"rbac":           "为角色更新 API 路径权限失败，更新失败",
	"verification":   "确认绑定 TOTP 设备失败，非法用户",
	"favorites":      "创建收藏夹失败，数据存储时出错",
	"history":        "更新或创建用户浏览历史成功",
	"greeting":       "Hello Beautiful World",
	"probes":         "{\"status\":\"unavailable\"}",
	"stagingsecrets": "获取预生产环境后端环境变量机密成功",
	"comments":       "获取视频评论列表成功，长度为零",
	"danmaku":        "弹幕发送失败，存储弹幕数据失败",
	"tags":           "搜索视频 TAG 时出错，未知原因",
	"videos":         "上传视频失败，UUID 不存在",
	"votes":          "获取用户 UID 失败",
}

func TestDomainExpressionPhysicalRemoval(t *testing.T) {
	f := platformCheckout(t, "domain-expression-physical-removal")
	positive, err := os.ReadFile(f.binary("server"))
	if err != nil {
		t.Fatal(err)
	}
	fullDeps := strings.Fields(string(f.command("full dependencies", "go", []string{"list", "-deps", "./cmd/server"}, 0)))
	dirs := domainRemovalManifests(t, f.dir)
	if len(dirs) != len(domainCopyMarkers) {
		t.Fatalf("domain markers %d do not cover %d owners with a wire or asset-journal marker", len(domainCopyMarkers), len(dirs))
	}
	mainSource, err := os.ReadFile(filepath.Join(f.root, "tests/arch/testdata/favoritesremoval/plan/main.go"))
	if err != nil {
		t.Fatal(err)
	}
	writeRemovalFile(t, filepath.Join(f.dir, "cmd/copycut/main.go"), bytes.ReplaceAll(mainSource, []byte("/catalog/testshape"), []byte("/catalog/copycut")))
	for _, manifest := range dirs {
		dir := filepath.Dir(manifest)
		name := filepath.Base(dir)
		relative, err := filepath.Rel(f.dir, dir)
		if err != nil {
			t.Fatal(err)
		}
		owner := filepath.ToSlash(relative)
		marker := domainCopyMarkers[name]
		if marker == "" || !bytes.Contains(positive, []byte(marker)) || !linkedDomain(fullDeps, owner) {
			t.Fatalf("invalid full control owner %s marker %q", owner, marker)
		}
		if !t.Run(name, func(t *testing.T) {
			cut := *f
			cut.t = t
			// Hold the exact bytes outside the module for the next independent case.
			saved := filepath.Join(t.TempDir(), "removed-owner")
			if err := os.Rename(dir, saved); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(dir); !os.IsNotExist(err) {
				t.Fatal("owner still present", err)
			}
			t.Cleanup(func() {
				if err := os.Rename(saved, dir); err != nil {
					t.Fatal(err)
				}
			})
			survivor, route, want := "domains.greeting.http", "/?something=Beautiful", "Hello Beautiful World"
			if name == "greeting" {
				survivor, route, want = "domains.probes.http", "/healthz", `{"status":"ok"}`
			}
			selected := copyRemovalSelection(survivor)
			writeRemovalProfile(&cut, "copycut", selected)
			regenerateRemovalProfile(&cut, "copycut")
			cut.catalog("check", "copycut", 0)
			cut.startCold()
			exe := cut.binary("copycut")
			data, err := os.ReadFile(exe)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(data, []byte(marker)) {
				t.Fatalf("removed %s retained its owned resource %q", owner, marker)
			}
			deps := strings.Fields(string(cut.command("cut dependencies", "go", []string{"list", "-deps", "./cmd/copycut"}, 0)))
			if linkedDomain(deps, owner) {
				t.Fatal("deleted leaf linked into survivor", owner)
			}
			checkSurvivingCopyRoute(t, exe, route, want)
			evidence := struct {
				Owner, Marker, FullSHA256, CutSHA256, Route, Body string
				Cold                                              bool
				Selected, FullDependencies, CutDependencies       []string
			}{
				owner, marker, fmt.Sprintf("%x", sha256.Sum256(positive)), fmt.Sprintf("%x", sha256.Sum256(data)), route, want, cut.data.ColdCacheInitiallyEmpty, selected, fullDeps, deps,
			}
			writeMatrixEvidence(t, "domain-copy-"+name, evidence)
			t.Logf("owner=%s full marker present, cut marker absent, cut dependencies=%d, GET %s 200 %q", owner, len(deps), route, want)
		}) {
			return
		}
	}
}
func copyRemovalSelection(survivor string) []string {
	return []string{"system.config.source", "system.telemetry.logger", "system.http.accept", survivor}
}

func domainRemovalManifests(t *testing.T, module string) []string {
	t.Helper()
	owners := map[string]bool{}
	for _, u := range readGateInventory(t, module).declarations() {
		if !strings.HasPrefix(u.owner, "extensions/domains/") {
			continue
		}
		routes := slices.ContainsFunc(u.Contributes, func(c spi.Contribution) bool { return c.Slot == "transport.http.routes" })
		journal := slices.ContainsFunc(u.Provides, func(c spi.Capability) bool { return c.Name == "assets.journal" })
		if routes || journal {
			// The Mongo and SQLite journals each live in their asset owner's
			// adapter; removal always cuts the whole business leaf.
			owner, _, _ := strings.Cut(u.owner, "/adapters/")
			owners[filepath.Join(module, filepath.FromSlash(owner), "extension.json")] = true
		}
	}
	return slices.Sorted(maps.Keys(owners))
}

func linkedDomain(deps []string, owner string) bool {
	for _, dep := range deps {
		if under(dep, product+"/"+owner) {
			return true
		}
	}
	return false
}

// Run the real selected owners, HTTP listener and generated catalog. The fixture
// supplies only a deterministic stdin shutdown so this works on Windows and Unix.
func checkSurvivingCopyRoute(t *testing.T, exe, route, want string) {
	t.Helper()
	checkCopyRoutes(t, exe, copyRequest{route, http.StatusOK, want})
}

type copyRequest struct {
	path   string
	status int
	body   string
}

func checkCopyRoutes(t *testing.T, exe string, requests ...copyRequest) {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	_, port, err := net.SplitHostPort(address)
	if err != nil {
		t.Fatal(err)
	}
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "serve")
	cmd.Dir = t.TempDir()
	cmd.Env = []string{"SystemRoot=" + os.Getenv("SystemRoot"), "SERVER_HOST=127.0.0.1", "SERVER_PORT=" + port, "SERVER_ENV=dev", "SERVER_TLS_MODE=proxy", "LOG_LEVEL=error"}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = io.WriteString(stdin, "stop\n")
		_ = stdin.Close()
		if err := cmd.Wait(); err != nil {
			t.Errorf("survivor exit: %v %s", err, stderr.String())
		}
	}()
	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		if scanner.Text() != "matrix site ready" {
			continue
		}
		client := http.Client{Timeout: 5 * time.Second}
		defer client.CloseIdleConnections()
		for _, req := range requests {
			resp, err := client.Get("http://" + address + req.path)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != req.status || string(body) != req.body {
				t.Fatalf("GET %s: got %d %q, want %d %q", req.path, resp.StatusCode, body, req.status, req.body)
			}
		}
		return
	}
	t.Fatalf("surviving site did not report ready: %v", scanner.Err())
}
