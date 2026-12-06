package textnorm_test

import (
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/textnorm"
)

func TestCJKVariantNormalizationAndPinyin(t *testing.T) {
	if got := textnorm.Normalize("　音樂現場　２０２６ "); got != "音乐现场 2026" {
		t.Fatalf("Normalize T2S+width = %q, want %q", got, "音乐现场 2026")
	}
	py := textnorm.BuildPinyin("音樂現場", []string{"動畫"})
	for _, want := range []string{"yinyuexianchang", "yyxc", "donghua", "dh"} {
		if !strings.Contains(py, want) {
			t.Fatalf("BuildPinyin = %q, missing expected token %q", py, want)
		}
	}
}

func TestSuggestPinyinAndLevenshteinDidYouMean(t *testing.T) {
	docs := []api.SearchDocument{
		{
			ID:     "v1",
			Kind:   api.KindVideo,
			Title:  "音乐现场精选",
			Pinyin: textnorm.BuildPinyin("音乐现场精选", []string{"音乐"}),
			Tags:   []string{"音乐", "dokidoki"},
			Views:  5000,
		},
		{
			ID:     "v2",
			Kind:   api.KindVideo,
			Title:  "动画制作教程",
			Pinyin: textnorm.BuildPinyin("动画制作教程", []string{"动画"}),
			Tags:   []string{"动画"},
			Views:  2000,
		},
	}
	hotTerms := []api.HotTerm{
		{NormalizedQuery: "音乐节", DisplayQuery: "音乐节", Score: 95},
		{NormalizedQuery: "屏蔽词", DisplayQuery: "屏蔽词", Score: 999, Blocked: true},
	}

	cands := textnorm.BuildSuggestions("yinyue", nil, hotTerms, docs, 10)
	if len(cands) < 2 {
		t.Fatalf("expected pinyin suggestions for 'yinyue', got %+v", cands)
	}
	if cands[0].Text != "音乐节" || cands[0].Source != "hot" {
		t.Fatalf("expected hot term ranked first for 'yinyue', got %+v", cands[0])
	}
	for _, c := range cands {
		if c.Text == "屏蔽词" {
			t.Fatalf("blocked hot term must never appear in suggestions")
		}
	}

	// Traditional Chinese prefix matches Simplified indexed document seamlessly.
	tradCands := textnorm.BuildSuggestions("動畫", nil, hotTerms, docs, 5)
	if len(tradCands) == 0 || tradCands[0].Text != "动画制作教程" {
		t.Fatalf("expected T2S prefix suggestion for '動畫', got %+v", tradCands)
	}

	// Levenshtein typo correction.
	vocab := []string{"dokidoki", "minecraft", "音乐现场精选"}
	dym, dist := textnorm.DidYouMean("dokidko", vocab, 2)
	if dym != "dokidoki" || dist != 2 {
		t.Fatalf("DidYouMean(dokidko) = (%q, %d), want (dokidoki, 2)", dym, dist)
	}
	if exact, d := textnorm.DidYouMean("dokidoki", vocab, 2); exact != "" || d != 0 {
		t.Fatalf("exact match should not trigger didYouMean, got (%q, %d)", exact, d)
	}
}

func TestLexicalScoreSynonymsExclusionsAndRRF(t *testing.T) {
	synonyms := []api.SynonymGroup{
		{
			GroupID:         "g1",
			Terms:           []string{"二次元", "ACG", "动漫"},
			NormalizedTerms: []string{"二次元", "acg", "动漫"},
			Enabled:         true,
		},
	}
	doc := api.SearchDocument{
		ID:     "a1",
		Kind:   api.KindArticle,
		Title:  "动漫音乐年度盘点",
		Body:   "这是一篇关于live演出的深度长文。",
		Tags:   []string{"音乐", "盘点"},
		Topics: []string{"年度回顾"},
	}

	score, ok := textnorm.LexicalScore(doc, "ACG", []string{"live演出"}, []string{"剧透"}, []string{"年度回顾"}, synonyms)
	if !ok || score <= 0 {
		t.Fatalf("expected synonym + exact phrase + topic match, got score=%v ok=%v", score, ok)
	}
	if _, ok := textnorm.LexicalScore(doc, "ACG", nil, []string{"盘点"}, nil, synonyms); ok {
		t.Fatalf("expected excluded term to reject document")
	}

	// RRF alpha sensitivity test: docA tops lexical, docB tops vector.
	lex := []textnorm.RankedItem{{Key: "docA", Score: 10}, {Key: "docB", Score: 2}}
	vec := []textnorm.RankedItem{{Key: "docB", Score: 0.99}, {Key: "docA", Score: 0.20}}

	lexHeavy := textnorm.FuseRRF(lex, vec, 0.1, 60)
	if lexHeavy[0].Key != "docA" {
		t.Fatalf("alpha=0.1 should rank lexical leader docA first, got %+v", lexHeavy)
	}
	vecHeavy := textnorm.FuseRRF(lex, vec, 0.9, 60)
	if vecHeavy[0].Key != "docB" {
		t.Fatalf("alpha=0.9 should rank vector leader docB first, got %+v", vecHeavy)
	}
}
