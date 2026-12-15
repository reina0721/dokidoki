package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSurfaceCheckDiffAndUpgradeGate(t *testing.T) {
	dir := t.TempDir()
	leafDir := filepath.Join(dir, "extensions", "domains", "video", "votes")
	if err := os.MkdirAll(filepath.Join(leafDir, "internal", "store"), 0755); err != nil {
		t.Fatal(err)
	}

	manifestV1 := `{
  "format": 2,
  "id": "domains.votes",
  "version": "1.0.0",
  "spi": { "major": 1, "minMinor": 0, "maxMinor": 0 },
  "units": [
    {
      "id": "domains.votes.http",
      "register": "Register",
      "config": ["VOTE_RATE_LIMIT"],
      "contributes": [
        { "slot": "transport.http.routes", "major": 1, "ids": ["POST /api/v1/votes"], "to": "in.Routes" },
        { "slot": "runtimecfg.schemas", "major": 1, "ids": ["votes"], "to": "in.Schemas" },
        { "slot": "datastore.schemas", "major": 1, "ids": ["video-votes"], "to": "in.Setup" }
      ]
    }
  ]
}
`
	manifestFile := filepath.Join(leafDir, "extension.json")
	if err := os.WriteFile(manifestFile, []byte(manifestV1), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(leafDir, "openapi.yaml"), []byte("paths:\n  /api/v1/votes:\n    post: {}\n"), 0644); err != nil {
		t.Fatal(err)
	}

	lockPath := filepath.Join(dir, "docs", "specs", "surface-lock.json")
	var stdout, stderr bytes.Buffer

	// 1. Initial record succeeds and captures external routes, config keys, runtimeSchemas, and dbSetups.
	if code := runSurfaceCLI([]string{"record", "-root", dir, "-lock", lockPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("initial record failed (%d): %s", code, stderr.String())
	}
	rawLock, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	var recorded SurfaceLock
	if err := json.Unmarshal(rawLock, &recorded); err != nil {
		t.Fatal(err)
	}
	if len(recorded.HTTPRoutes) != 1 || len(recorded.DBSetups) != 1 || len(recorded.RuntimeSchemas) != 1 {
		t.Fatalf("unexpected recorded surface counts: routes=%d dbSetups=%d runtimeSchemas=%d",
			len(recorded.HTTPRoutes), len(recorded.DBSetups), len(recorded.RuntimeSchemas))
	}

	// 2. Check passes on unchanged tree and ignores internal Go struct changes.
	if err := os.WriteFile(filepath.Join(leafDir, "internal", "store", "doc.go"), []byte("package store\ntype voteDoc struct { Internal int `store:\"internal\"` }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runSurfaceCLI([]string{"check", "-root", dir, "-lock", lockPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("check failed (%d): %s", code, stderr.String())
	}

	// 3. Additive HTTP route causes SURFACE_DRIFT on check, and record succeeds without upgrade guide.
	manifestAdditive := strings.Replace(manifestV1, `"POST /api/v1/votes"`, `"POST /api/v1/votes", "GET /api/v1/votes"`, 1)
	if err := os.WriteFile(manifestFile, []byte(manifestAdditive), 0644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runSurfaceCLI([]string{"check", "-root", dir, "-lock", lockPath}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "SURFACE_DRIFT") {
		t.Fatalf("expected SURFACE_DRIFT on additive route, got code=%d stderr=%s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := runSurfaceCLI([]string{"record", "-root", dir, "-lock", lockPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("additive record should succeed without upgrade guide: %s", stderr.String())
	}

	// 4. Negative control: removing an HTTP route is BREAKING; record without -upgrade-guide fails.
	if err := os.WriteFile(manifestFile, []byte(manifestV1), 0644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runSurfaceCLI([]string{"record", "-root", dir, "-lock", lockPath}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "BREAKING_SURFACE_CHANGE") {
		t.Fatalf("expected BREAKING_SURFACE_CHANGE without upgrade guide, got code=%d stderr=%s", code, stderr.String())
	}

	// 5. Supplying a valid bounded upgrade guide unlocks recording the breaking change.
	guidePath := filepath.Join(dir, "docs", "changelog", "upgrades", "v1-vote-routes.md")
	if err := os.MkdirAll(filepath.Dir(guidePath), 0755); err != nil {
		t.Fatal(err)
	}
	guideBody := "# Vote Route Migration\n\n## 变更\n\n移除 `GET /api/v1/votes` 路由。\n\n## 迁移\n\n客户端改用作品详情内嵌的投票汇总字段。\n\n## 回切与双向兼容\n\n回滚二进制即可恢复旧路由，持久化数据零破坏。\n"
	if err := os.WriteFile(guidePath, []byte(guideBody), 0644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runSurfaceCLI([]string{"record", "-root", dir, "-lock", lockPath, "-upgrade-guide", guidePath}, &stdout, &stderr); code != 0 {
		t.Fatalf("record with valid upgrade guide failed (%d): %s", code, stderr.String())
	}

	// 6. Negative control: removing runtimecfg.schemas or datastore.schemas IDs is BREAKING.
	manifestRemovedSchema := strings.Replace(manifestV1, `"ids": ["votes"]`, `"ids": []`, 1)
	manifestRemovedSchema = strings.Replace(manifestRemovedSchema, `"ids": ["video-votes"]`, `"ids": []`, 1)
	if err := os.WriteFile(manifestFile, []byte(manifestRemovedSchema), 0644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runSurfaceCLI([]string{"check", "-root", dir, "-lock", lockPath}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "BREAKING_SURFACE_DRIFT") {
		t.Fatalf("expected BREAKING_SURFACE_DRIFT on removed schema slots, got code=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"surface": "runtime-schema"`) || !strings.Contains(stdout.String(), `"surface": "db-setup"`) {
		t.Fatalf("expected both runtime-schema and db-setup diffs, got:\n%s", stdout.String())
	}
}
