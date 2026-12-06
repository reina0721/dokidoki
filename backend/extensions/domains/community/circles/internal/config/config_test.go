package config_test

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/internal/config"
)

type stubReader struct {
	raw   []byte
	found bool
}

func (s stubReader) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	if ns != config.Namespace || !s.found {
		return nil, 0, false, nil
	}
	return s.raw, 3, true, nil
}

func TestSchemaSpecAndDynamicLoadWithoutJSONTags(t *testing.T) {
	spec := config.SchemaSpec()
	if spec.Namespace != "circles" || spec.Owner != "domains.circles" {
		t.Fatalf("unexpected schema header: %+v", spec)
	}
	wantKeys := map[string]bool{
		"creationApprovalMode": false,
		"maxCirclesPerUser":    false,
		"maxFlairsPerCircle":   false,
		"dailyCheckinBaseExp":  false,
		"streakBonusExp":       false,
		"maxStreakBonusDays":   false,
		"hotGravity":           false,
		"defaultRankLadder":    false,
	}
	for _, f := range spec.Fields {
		if _, ok := wantKeys[f.Key]; !ok {
			t.Errorf("unexpected schema key %q", f.Key)
		}
		wantKeys[f.Key] = true
		if !f.HotReload {
			t.Errorf("field %q should support hotReload", f.Key)
		}
	}
	for k, seen := range wantKeys {
		if !seen {
			t.Errorf("missing required schema field %q", k)
		}
	}

	def := config.Load(context.Background(), nil)
	if def.CreationApprovalMode != api.ApprovalModeManual || def.MaxCirclesPerUser != 5 || def.MaxFlairsPerCircle != 20 ||
		def.DailyCheckinBaseExp != 10 || def.StreakBonusExp != 2 || def.MaxStreakBonusDays != 15 || def.HotGravity != 1.5 {
		t.Fatalf("unexpected defaults: %+v", def)
	}

	raw := []byte(`{
		"creationApprovalMode": "auto",
		"maxCirclesPerUser": 12,
		"maxFlairsPerCircle": 30,
		"dailyCheckinBaseExp": 25,
		"streakBonusExp": 5,
		"maxStreakBonusDays": 10,
		"hotGravity": 2.2,
		"defaultRankLadder": [
			{"level": 1, "title": "Seedling", "minExp": 0},
			{"level": 2, "title": "Sprout", "minExp": 30}
		]
	}`)
	loaded := config.Load(context.Background(), stubReader{raw: raw, found: true})
	if loaded.CreationApprovalMode != api.ApprovalModeAuto || loaded.MaxCirclesPerUser != 12 || loaded.MaxFlairsPerCircle != 30 ||
		loaded.DailyCheckinBaseExp != 25 || loaded.StreakBonusExp != 5 || loaded.MaxStreakBonusDays != 10 || loaded.HotGravity != 2.2 {
		t.Fatalf("camelCase runtimecfg override did not bind cleanly: %+v", loaded)
	}
	if len(loaded.DefaultRankLadder) != 2 || loaded.DefaultRankLadder[1].Title != "Sprout" || loaded.DefaultRankLadder[1].MinExp != 30 {
		t.Fatalf("unexpected custom default rank ladder: %+v", loaded.DefaultRankLadder)
	}
}

func TestValidateAndResolveRankLadder(t *testing.T) {
	valid := []api.RankTier{
		{Level: 1, Title: "Novice", MinExp: 0},
		{Level: 2, Title: "Apprentice", MinExp: 20},
		{Level: 3, Title: "Master", MinExp: 100},
	}
	if !config.ValidateRankLadder(valid) {
		t.Fatal("expected valid ladder to pass")
	}

	cases := [][]api.RankTier{
		nil,
		{{Level: 1, Title: "BadStart", MinExp: 10}},
		{{Level: 2, Title: "WrongLevel", MinExp: 0}},
		{{Level: 1, Title: "A", MinExp: 0}, {Level: 2, Title: "B", MinExp: 0}},
		{{Level: 1, Title: " ", MinExp: 0}},
	}
	for i, tc := range cases {
		if config.ValidateRankLadder(tc) {
			t.Errorf("case %d unexpectedly passed ValidateRankLadder", i)
		}
	}

	if lvl, title := config.ResolveRank(0, valid); lvl != 1 || title != "Novice" {
		t.Fatalf("exp 0 => (%d,%q)", lvl, title)
	}
	if lvl, title := config.ResolveRank(20, valid); lvl != 2 || title != "Apprentice" {
		t.Fatalf("exp 20 => (%d,%q)", lvl, title)
	}
	if lvl, title := config.ResolveRank(999, valid); lvl != 3 || title != "Master" {
		t.Fatalf("exp 999 => (%d,%q)", lvl, title)
	}
}
