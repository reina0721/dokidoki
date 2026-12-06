package richparse

import (
	"fmt"
	"strings"
	"testing"
)

func TestParseTimestamps(t *testing.T) {
	if got := ParseTimestamps("01:23", 0); got != nil {
		t.Fatalf("expected nil when maxDurationSeconds <= 0, got %+v", got)
	}
	text := "Jump to 01:23 and (1:02:03) or 99:59; ignore https://example.com:80 and 12:34:56:78 and v01:05 and 00:65!"
	got := ParseTimestamps(text, 4000)
	if len(got) != 2 {
		t.Fatalf("expected 2 valid timestamps, got %+v", got)
	}
	if got[0].Raw != "01:23" || got[0].Seconds != 83 || text[got[0].Offset:got[0].Offset+got[0].Length] != "01:23" {
		t.Fatalf("unexpected first timestamp: %+v", got[0])
	}
	if got[1].Raw != "1:02:03" || got[1].Seconds != 3723 || text[got[1].Offset:got[1].Offset+got[1].Length] != "1:02:03" {
		t.Fatalf("unexpected second timestamp: %+v", got[1])
	}

	// Verify MaxTimestamps cap at 20.
	var parts []string
	for i := 0; i < 30; i++ {
		parts = append(parts, fmt.Sprintf("00:%02d", i))
	}
	capped := ParseTimestamps(strings.Join(parts, " "), 300)
	if len(capped) != MaxTimestamps {
		t.Fatalf("expected cap %d, got %d", MaxTimestamps, len(capped))
	}
}

func TestExtractMentionHandles(t *testing.T) {
	text := "Hi @Alice, check with @bob_2 and @ALICE. Also email test@example.com should be ignored, plus @carol-dev!"
	got := ExtractMentionHandles(text, 10)
	want := []string{"alice", "bob_2", "carol-dev"}
	if len(got) != len(want) {
		t.Fatalf("mentions mismatch: got=%v want=%v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("mentions[%d] = %q, want %q", i, got[i], want[i])
		}
	}

	var many []string
	for i := 0; i < 20; i++ {
		many = append(many, fmt.Sprintf("@user%d", i))
	}
	capped := ExtractMentionHandles(strings.Join(many, " "), 0)
	if len(capped) != MaxMentions {
		t.Fatalf("expected cap %d, got %d", MaxMentions, len(capped))
	}
}

func TestComputeHotScoreOrdering(t *testing.T) {
	baseTime := int64(1750000000000)
	plain := ComputeHotScore(0, 0, 0, false, false, baseTime)
	upvoted := ComputeHotScore(10, 0, 0, false, false, baseTime)
	downvoted := ComputeHotScore(0, 10, 0, false, false, baseTime)
	withReplies := ComputeHotScore(0, 0, 10, false, false, baseTime)
	authorLiked := ComputeHotScore(0, 0, 0, true, false, baseTime)
	authorReplied := ComputeHotScore(0, 0, 0, false, true, baseTime)
	newer := ComputeHotScore(0, 0, 0, false, false, baseTime+3600*1000)

	if !(downvoted < plain && plain < upvoted && plain < withReplies && upvoted < authorLiked && authorLiked < authorReplied) {
		t.Fatalf("unexpected score ordering: down=%f plain=%f up=%f replies=%f liked=%f replied=%f",
			downvoted, plain, upvoted, withReplies, authorLiked, authorReplied)
	}
	if !(newer > plain) {
		t.Fatalf("expected newer score (%f) > older score (%f)", newer, plain)
	}
}
