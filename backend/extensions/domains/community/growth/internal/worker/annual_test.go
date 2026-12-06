package worker

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
)

type fakeClock struct{ t time.Time }

func (c fakeClock) Now() time.Time { return c.t }

type fakeAnnualStore struct {
	api.Store
	candidates []struct {
		AccountID string
		UID       int64
	}
	existing  map[string]bool
	generated []string
	failOn    string
}

func (f *fakeAnnualStore) GenerateAnnualReportSnapshot(_ context.Context, accountID string, uid int64, year int, now int64) (api.AnnualReport, bool, error) {
	if accountID == f.failOn {
		return api.AnnualReport{}, false, errors.New("boom")
	}
	key := accountID
	if f.existing[key] {
		return api.AnnualReport{AccountID: accountID, UID: uid, Year: year, GeneratedAt: now}, false, nil
	}
	if f.existing == nil {
		f.existing = map[string]bool{}
	}
	f.existing[key] = true
	f.generated = append(f.generated, accountID)
	return api.AnnualReport{AccountID: accountID, UID: uid, Year: year, GeneratedAt: now}, true, nil
}

func (f *fakeAnnualStore) ListAnnualReportCandidateAccounts(_ context.Context, afterAccountID string, limit int) ([]struct {
	AccountID string
	UID       int64
}, error) {
	var out []struct {
		AccountID string
		UID       int64
	}
	for _, c := range f.candidates {
		if afterAccountID != "" && c.AccountID <= afterAccountID {
			continue
		}
		out = append(out, c)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func TestAnnualReportWorkerBatchAndSingleAccount(t *testing.T) {
	st := &fakeAnnualStore{
		candidates: []struct {
			AccountID string
			UID       int64
		}{
			{AccountID: "acct-1", UID: 1001},
			{AccountID: "acct-2", UID: 1002},
			{AccountID: "acct-3", UID: 1003},
		},
		existing: map[string]bool{"acct-2": true},
	}
	runner := AnnualReportRunner{
		Store: st,
		Clock: fakeClock{t: time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC)},
	}
	spec := runner.HandlerSpec()
	if spec.ID != "growth.generate-annual-report" || spec.Queue != jobs.QueueHeavy || spec.Kind != "growth.generate-annual-report" {
		t.Fatalf("unexpected handler spec: %+v", spec)
	}

	var stages []string
	hb := func(_ context.Context, _ int, stage string) error {
		stages = append(stages, stage)
		return nil
	}
	summary, err := runner.Run(t.Context(), AnnualReportJobPayload{Year: 2026}, hb)
	if err != nil {
		t.Fatalf("Run batch failed: %v", err)
	}
	if summary.Year != 2026 || summary.Processed != 3 || summary.Created != 2 || summary.Skipped != 1 {
		t.Fatalf("unexpected batch summary: %+v", summary)
	}
	if len(stages) < 2 || stages[len(stages)-1] != "completed" {
		t.Fatalf("unexpected heartbeat stages: %v", stages)
	}

	// Single-account via HandlerSpec Handle JSON payload (case-insensitive camelCase).
	err = spec.Handle(t.Context(), jobs.JobContext{
		JobID:   "job-1",
		Queue:   jobs.QueueHeavy,
		Kind:    spec.Kind,
		Payload: []byte(`{"year":2026,"accountId":"acct-single","uid":9001}`),
	})
	if err != nil {
		t.Fatalf("Handle single account failed: %v", err)
	}
	if !st.existing["acct-single"] {
		t.Fatal("expected acct-single snapshot generated")
	}

	// Invalid year rejected cleanly.
	if _, err := runner.Run(t.Context(), AnnualReportJobPayload{Year: 1999}, nil); !errors.Is(err, api.ErrInvalidYear) {
		t.Fatalf("expected ErrInvalidYear, got %v", err)
	}
}
