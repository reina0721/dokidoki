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
	modelV1 := `package store

type voteMeta struct {
	Source string ` + "`store:\"source\"`" + `
}

type voteDoc struct {
	ID      string   ` + "`store:\"_id\"`" + `
	VideoID int64    ` + "`store:\"video_id\"`" + `
	Score   int      ` + "`store:\"score\"`" + `
	Meta    voteMeta ` + "`store:\",inline\"`" + `
	Ignored string   ` + "`store:\"-\"`" + `
}
`
	modelFile := filepath.Join(leafDir, "internal", "store", "doc.go")
	if err := os.WriteFile(modelFile, []byte(modelV1), 0644); err != nil {
		t.Fatal(err)
	}

	lockPath := filepath.Join(dir, "docs", "specs", "surface-lock.json")
	var stdout, stderr bytes.Buffer

	// 1. Initial record succeeds and captures routes, runtimeSchemas, dbSetups, and persistedModels.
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
	if len(recorded.DBSetups) != 1 || len(recorded.RuntimeSchemas) != 1 || len(recorded.PersistedModels) != 2 {
		t.Fatalf("unexpected recorded surface counts: dbSetups=%d runtimeSchemas=%d persistedModels=%d",
			len(recorded.DBSetups), len(recorded.RuntimeSchemas), len(recorded.PersistedModels))
	}

	// 2. Check passes on unchanged tree.
	stdout.Reset()
	stderr.Reset()
	if code := runSurfaceCLI([]string{"check", "-root", dir, "-lock", lockPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("check failed (%d): %s", code, stderr.String())
	}

	// 3. Additive store field causes SURFACE_DRIFT on check, but record succeeds without upgrade guide.
	modelAdditive := strings.Replace(modelV1, "Score   int      `store:\"score\"`", "Score   int      `store:\"score\"`\n\tWeight  int      `store:\"weight,omitempty\"`", 1)
	if err := os.WriteFile(modelFile, []byte(modelAdditive), 0644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runSurfaceCLI([]string{"check", "-root", dir, "-lock", lockPath}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "SURFACE_DRIFT") {
		t.Fatalf("expected SURFACE_DRIFT on additive field, got code=%d stderr=%s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := runSurfaceCLI([]string{"record", "-root", dir, "-lock", lockPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("additive record should succeed without upgrade guide: %s", stderr.String())
	}

	// 4. Negative control: renaming store field "score" -> "points" is BREAKING; record without -upgrade-guide fails.
	modelBreaking := strings.Replace(modelAdditive, "`store:\"score\"`", "`store:\"points\"`", 1)
	if err := os.WriteFile(modelFile, []byte(modelBreaking), 0644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runSurfaceCLI([]string{"record", "-root", dir, "-lock", lockPath}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "BREAKING_SURFACE_CHANGE") {
		t.Fatalf("expected BREAKING_SURFACE_CHANGE without upgrade guide, got code=%d stderr=%s", code, stderr.String())
	}

	// 5. Supplying a valid bounded upgrade guide unlocks recording the breaking change.
	guidePath := filepath.Join(dir, "docs", "changelog", "upgrades", "v1-vote-points.md")
	if err := os.MkdirAll(filepath.Dir(guidePath), 0755); err != nil {
		t.Fatal(err)
	}
	guideBody := "# Vote Store Field Migration\n\n## 变更\n\n`voteDoc.score` 重命名为 `points`。\n\n## 迁移\n\n运行离线投影迁移脚本后再切换新二进制。\n\n## 回切与双向兼容\n\n过渡期双写 `score` 与 `points`，确认稳定前保留旧字段以支持进程回切。\n"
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

func TestSurfaceLockUnmarshalLegacyBSONModels(t *testing.T) {
	raw := `{
  "schema": 1,
  "httpRoutes": [],
  "openAPIFiles": [],
  "configUnits": [],
  "dbSetups": [],
  "bsonModels": [
    {
      "leaf": "extensions/domains/video/votes",
      "pkg": "extensions/domains/video/votes/internal/store",
      "struct": "voteDoc",
      "fields": ["_id", "score"]
    }
  ]
}`
	var lock SurfaceLock
	if err := json.Unmarshal([]byte(raw), &lock); err != nil {
		t.Fatal(err)
	}
	if len(lock.PersistedModels) != 1 || lock.PersistedModels[0].Struct != "voteDoc" {
		t.Fatalf("expected legacy bsonModels fallback to populate PersistedModels, got %+v", lock.PersistedModels)
	}
}
