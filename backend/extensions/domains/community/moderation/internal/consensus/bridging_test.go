package consensus

import (
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
)

func buildPolarizedHistory() []api.CommunityNoteRating {
	// Historical polarized notes establish two distinct perspective clusters:
	// Group A: a1..a8 agree with hist-1 and disagree with hist-2.
	// Group B: b1..b6 disagree with hist-1 and agree with hist-2.
	groupA := []string{"a1", "a2", "a3", "a4", "a5", "a6", "a7", "a8"}
	groupB := []string{"b1", "b2", "b3", "b4", "b5", "b6"}

	var history []api.CommunityNoteRating
	for _, u := range groupA {
		history = append(history,
			api.CommunityNoteRating{NoteID: "hist-1", RaterAccountID: u, Helpfulness: api.RatingHelpful},
			api.CommunityNoteRating{NoteID: "hist-2", RaterAccountID: u, Helpfulness: api.RatingNotHelpful},
		)
	}
	for _, u := range groupB {
		history = append(history,
			api.CommunityNoteRating{NoteID: "hist-1", RaterAccountID: u, Helpfulness: api.RatingNotHelpful},
			api.CommunityNoteRating{NoteID: "hist-2", RaterAccountID: u, Helpfulness: api.RatingHelpful},
		)
	}
	return history
}

func TestBridgingConsensusPassesCrossPerspectiveAgreement(t *testing.T) {
	history := buildPolarizedHistory()
	params := Params{
		MinRaters:              5,
		MinHelpfulRatio:        0.70,
		MinClusterHelpfulRatio: 0.60,
	}

	// Note receives helpful ratings from BOTH perspective clusters (3 from A, 3 from B).
	noteRatings := []api.CommunityNoteRating{
		{NoteID: "note-bridge", RaterAccountID: "a1", Helpfulness: api.RatingHelpful},
		{NoteID: "note-bridge", RaterAccountID: "a2", Helpfulness: api.RatingHelpful},
		{NoteID: "note-bridge", RaterAccountID: "a3", Helpfulness: api.RatingHelpful},
		{NoteID: "note-bridge", RaterAccountID: "b1", Helpfulness: api.RatingHelpful},
		{NoteID: "note-bridge", RaterAccountID: "b2", Helpfulness: api.RatingHelpful},
		{NoteID: "note-bridge", RaterAccountID: "b3", Helpfulness: api.RatingHelpful},
	}

	out := Evaluate("note-bridge", noteRatings, history, params)
	if out.Status != api.NoteStatusHelpful {
		t.Fatalf("expected bridging consensus to publish note as helpful, got %+v", out)
	}
	if out.GroupACount != 3 || out.GroupBCount != 3 {
		t.Fatalf("expected balanced clusters (3, 3), got (%d, %d)", out.GroupACount, out.GroupBCount)
	}
	if out.GroupAHelpfulRatio < 0.60 || out.GroupBHelpfulRatio < 0.60 || out.TotalHelpfulRatio < 0.70 {
		t.Fatalf("unexpected ratios: %+v", out)
	}
}

func TestBridgingConsensusRejectsSingleClusterBrigading(t *testing.T) {
	history := buildPolarizedHistory()
	params := Params{
		MinRaters:              5,
		MinHelpfulRatio:        0.70,
		MinClusterHelpfulRatio: 0.60,
	}

	t.Run("pure single-cluster brigade with zero opposite-cluster raters", func(t *testing.T) {
		brigade := []api.CommunityNoteRating{
			{NoteID: "note-brigade-1", RaterAccountID: "a1", Helpfulness: api.RatingHelpful},
			{NoteID: "note-brigade-1", RaterAccountID: "a2", Helpfulness: api.RatingHelpful},
			{NoteID: "note-brigade-1", RaterAccountID: "a3", Helpfulness: api.RatingHelpful},
			{NoteID: "note-brigade-1", RaterAccountID: "a4", Helpfulness: api.RatingHelpful},
			{NoteID: "note-brigade-1", RaterAccountID: "a5", Helpfulness: api.RatingHelpful},
			{NoteID: "note-brigade-1", RaterAccountID: "a6", Helpfulness: api.RatingHelpful},
			{NoteID: "note-brigade-1", RaterAccountID: "a7", Helpfulness: api.RatingHelpful},
		}
		out := Evaluate("note-brigade-1", brigade, history, params)
		if out.Status == api.NoteStatusHelpful {
			t.Fatalf("single-cluster brigade must NEVER publish note: %+v", out)
		}
		if out.Status != api.NoteStatusNeedsMoreRatings {
			t.Fatalf("expected needs_more_ratings, got %s", out.Status)
		}
	})

	t.Run("overwhelming one-sided majority with opposite cluster disagreeing", func(t *testing.T) {
		// 8/8 from Group A vote helpful, 2/2 from Group B vote not_helpful.
		// Overall helpful ratio = 8/10 = 0.80 >= 0.70 AND helpful count = 8 >= 5,
		// yet Group B helpful ratio = 0.0 < 0.60 -> MUST be blocked!
		partisan := []api.CommunityNoteRating{
			{NoteID: "note-partisan", RaterAccountID: "a1", Helpfulness: api.RatingHelpful},
			{NoteID: "note-partisan", RaterAccountID: "a2", Helpfulness: api.RatingHelpful},
			{NoteID: "note-partisan", RaterAccountID: "a3", Helpfulness: api.RatingHelpful},
			{NoteID: "note-partisan", RaterAccountID: "a4", Helpfulness: api.RatingHelpful},
			{NoteID: "note-partisan", RaterAccountID: "a5", Helpfulness: api.RatingHelpful},
			{NoteID: "note-partisan", RaterAccountID: "a6", Helpfulness: api.RatingHelpful},
			{NoteID: "note-partisan", RaterAccountID: "a7", Helpfulness: api.RatingHelpful},
			{NoteID: "note-partisan", RaterAccountID: "a8", Helpfulness: api.RatingHelpful},
			{NoteID: "note-partisan", RaterAccountID: "b1", Helpfulness: api.RatingNotHelpful},
			{NoteID: "note-partisan", RaterAccountID: "b2", Helpfulness: api.RatingNotHelpful},
		}
		out := Evaluate("note-partisan", partisan, history, params)
		if out.Status == api.NoteStatusHelpful {
			t.Fatalf("partisan note rejected by opposite cluster must NOT publish: %+v", out)
		}
		if out.TotalHelpfulRatio < 0.70 {
			t.Fatalf("expected overall ratio >= 0.70 to verify cluster guard triggered, got %.2f", out.TotalHelpfulRatio)
		}
		if out.GroupBHelpfulRatio != 0 {
			t.Fatalf("expected groupB helpful ratio 0, got %.2f", out.GroupBHelpfulRatio)
		}
	})
}

func TestBridgingConsensusDeterminismAndExplicitFactors(t *testing.T) {
	history := buildPolarizedHistory()
	reversed := slices.Clone(history)
	slices.Reverse(reversed)

	p1 := ComputePolarities(history, "target")
	p2 := ComputePolarities(reversed, "target")
	for k, v1 := range p1 {
		v2 := p2[k]
		if (v1 < 0) != (v2 < 0) {
			t.Fatalf("polarity cluster flipped for %s: %.4f vs %.4f", k, v1, v2)
		}
	}

	// Explicit factor scores also drive cluster partitioning directly.
	neg := -0.8
	pos := 0.8
	explicit := []api.CommunityNoteRating{
		{NoteID: "n-exp", RaterAccountID: "x1", Helpfulness: api.RatingHelpful, FactorScore: &neg},
		{NoteID: "n-exp", RaterAccountID: "x2", Helpfulness: api.RatingHelpful, FactorScore: &neg},
		{NoteID: "n-exp", RaterAccountID: "x3", Helpfulness: api.RatingHelpful, FactorScore: &neg},
		{NoteID: "n-exp", RaterAccountID: "y1", Helpfulness: api.RatingHelpful, FactorScore: &pos},
		{NoteID: "n-exp", RaterAccountID: "y2", Helpfulness: api.RatingHelpful, FactorScore: &pos},
	}
	out := Evaluate("n-exp", explicit, nil, Params{MinRaters: 5, MinHelpfulRatio: 0.70, MinClusterHelpfulRatio: 0.60})
	if out.Status != api.NoteStatusHelpful {
		t.Fatalf("expected explicit-factor bridging consensus to pass, got %+v", out)
	}
}
