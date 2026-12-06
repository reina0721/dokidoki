package hotscore

import (
	"testing"
	"time"
)

func TestWorkScoreTimeDecayAndGravity(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC).UnixMilli()
	oneHourAgo := now - int64(time.Hour/time.Millisecond)
	oneDayAgo := now - int64(24*time.Hour/time.Millisecond)

	recent := WorkScore(50, oneHourAgo, now, 1.8)
	older := WorkScore(50, oneDayAgo, now, 1.8)
	if recent <= older {
		t.Fatalf("expected recent work score (%f) > older work score (%f)", recent, older)
	}

	higherEng := WorkScore(500, oneHourAgo, now, 1.8)
	if higherEng <= recent {
		t.Fatalf("expected higher engagement score (%f) > lower engagement (%f)", higherEng, recent)
	}

	lowGravOld := WorkScore(100, oneDayAgo, now, 0.8)
	highGravOld := WorkScore(100, oneDayAgo, now, 2.5)
	if highGravOld >= lowGravOld {
		t.Fatalf("expected higher gravity (%f) to decay older work faster than lower gravity (%f)", highGravOld, lowGravOld)
	}
}

func TestTopicScoreAggregation(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC).UnixMilli()
	if got := TopicScore(0, nil, 0, now, 1.8); got != 0 {
		t.Fatalf("expected 0 score for empty topic, got %f", got)
	}

	activeTopic := TopicScore(3, []LinkSignal{
		{Engagement: 200, PublishedAt: now - int64(30*time.Minute/time.Millisecond)},
		{Engagement: 120, PublishedAt: now - int64(2*time.Hour/time.Millisecond)},
		{Engagement: 80, PublishedAt: now - int64(4*time.Hour/time.Millisecond)},
	}, now-int64(30*time.Minute/time.Millisecond), now, 1.8)

	quietTopic := TopicScore(1, []LinkSignal{
		{Engagement: 5, PublishedAt: now - int64(12*time.Hour/time.Millisecond)},
	}, now-int64(12*time.Hour/time.Millisecond), now, 1.8)

	if activeTopic <= quietTopic {
		t.Fatalf("expected active topic (%f) > quiet topic (%f)", activeTopic, quietTopic)
	}
}
