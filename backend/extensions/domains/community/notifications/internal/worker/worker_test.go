package worker

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/api"
)

type spyDispatcher struct {
	api.Dispatcher
	fanoutEvents []api.FanoutEvent
	digestRuns   int
}

func (s *spyDispatcher) ProcessFanout(_ context.Context, ev api.FanoutEvent, heartbeat func(context.Context, int, string) error) (int, error) {
	s.fanoutEvents = append(s.fanoutEvents, ev)
	if heartbeat != nil {
		_ = heartbeat(context.Background(), 100, "done")
	}
	return len(ev.ExplicitSubscriberIDs), nil
}

func (s *spyDispatcher) RunHourlyDigest(_ context.Context) (api.DigestRunStats, error) {
	s.digestRuns++
	return api.DigestRunStats{Scanned: 10, Sent: 4}, nil
}

func TestFanoutAndDigestJobSpecs(t *testing.T) {
	disp := &spyDispatcher{}
	fanout := FanoutHandler(disp)
	if fanout.ID != api.JobKindFanout || fanout.Queue != jobs.QueueGeneral || fanout.Kind != api.JobKindFanout {
		t.Fatalf("unexpected fanout handler spec: %+v", fanout)
	}

	payload, err := json.Marshal(map[string]any{
		"authorAccountId":       "creator-1",
		"authorUid":             42,
		"eventType":             api.EventSpecialPublish,
		"targetKind":            "video",
		"targetId":              "vid-99",
		"title":                 "New episode",
		"summary":               "Episode 12 is live",
		"linkPath":              "/video/vid-99",
		"explicitSubscriberIds": []string{"sub-a", "sub-b"},
		"useSpecialFollowers":   true,
	})
	if err != nil {
		t.Fatal(err)
	}

	var heartbeats int
	if err := fanout.Handle(t.Context(), jobs.JobContext{
		JobID:   "job-1",
		Queue:   jobs.QueueGeneral,
		Kind:    api.JobKindFanout,
		Payload: payload,
		Heartbeat: func(context.Context, int, string) error {
			heartbeats++
			return nil
		},
	}); err != nil {
		t.Fatalf("fanout.Handle: %v", err)
	}
	if len(disp.fanoutEvents) != 1 || disp.fanoutEvents[0].AuthorAccountID != "creator-1" || !disp.fanoutEvents[0].UseSpecialFollowers || len(disp.fanoutEvents[0].ExplicitSubscriberIDs) != 2 {
		t.Fatalf("unexpected decoded fanout event: %+v", disp.fanoutEvents)
	}
	if heartbeats != 1 {
		t.Fatalf("expected heartbeat callback to be forwarded, got %d", heartbeats)
	}

	// Malformed payload returns error.
	if err := fanout.Handle(t.Context(), jobs.JobContext{Payload: []byte("{invalid")}); err == nil {
		t.Fatal("expected error for malformed fanout payload")
	}

	// Heavy digest handler & hourly cron schedule.
	digestHandler := DigestHandler(disp)
	if digestHandler.ID != api.JobKindEmailDigest || digestHandler.Queue != jobs.QueueHeavy || digestHandler.Kind != api.JobKindEmailDigest {
		t.Fatalf("unexpected digest handler spec: %+v", digestHandler)
	}
	if err := digestHandler.Handle(t.Context(), jobs.JobContext{Queue: jobs.QueueHeavy, Kind: api.JobKindEmailDigest}); err != nil {
		t.Fatalf("digestHandler.Handle: %v", err)
	}
	if disp.digestRuns != 1 {
		t.Fatalf("expected RunHourlyDigest called once, got %d", disp.digestRuns)
	}

	sched := DigestSchedule()
	if sched.ID != api.ScheduleIDDigestCron || sched.Queue != jobs.QueueHeavy || sched.Kind != api.JobKindEmailDigest || sched.CronExpr != "0 * * * *" {
		t.Fatalf("unexpected digest schedule spec: %+v", sched)
	}
}
