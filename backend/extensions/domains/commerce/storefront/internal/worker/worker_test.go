package worker_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/internal/worker"
)

type stubWorkerStore struct {
	api.Store
	vipSwept      int
	showcaseSwept int
	retriedOrders []string
}

func (s *stubWorkerStore) SweepVIPSubscriptions(_ context.Context, _ int64) (api.VIPSweepSummary, error) {
	s.vipSwept++
	return api.VIPSweepSummary{RenewedCount: 2, BenefitsDispatched: 3}, nil
}

func (s *stubWorkerStore) SweepExpiredShowcaseReservations(_ context.Context, _ int64) (int, error) {
	s.showcaseSwept++
	return 4, nil
}

func (s *stubWorkerStore) RetryMallOrderGrant(_ context.Context, orderID string, _ int64) (api.MallOrder, error) {
	s.retriedOrders = append(s.retriedOrders, orderID)
	return api.MallOrder{OrderID: orderID, Status: api.MallOrderStatusGranted}, nil
}

type disabledCfg struct{}

func (disabledCfg) GetRaw(_ context.Context, _ string) ([]byte, int64, bool, error) {
	return []byte(`{"enabled":false}`), 1, true, nil
}

func TestStorefrontWorkerHandlersAndSchedules(t *testing.T) {
	st := &stubWorkerStore{}
	w := &worker.StorefrontWorker{Store: st}

	handlers := w.HandlerSpecs()
	if len(handlers) != 3 {
		t.Fatalf("expected 3 heavy handlers, got %d", len(handlers))
	}
	schedules := worker.ScheduleSpecs()
	if len(schedules) != 2 {
		t.Fatalf("expected 2 heavy schedules, got %d", len(schedules))
	}
	for _, sc := range schedules {
		if sc.Queue != jobs.QueueHeavy || sc.CronExpr == "" {
			t.Fatalf("invalid schedule spec: %+v", sc)
		}
	}

	// Execute all 3 handler specs.
	payload, _ := json.Marshal(map[string]string{"orderId": "ord-retry-99"})
	for _, h := range handlers {
		if h.Queue != jobs.QueueHeavy {
			t.Fatalf("handler %s must run on QueueHeavy", h.ID)
		}
		var err error
		if h.Kind == api.JobKindRetryDecorationGrant {
			err = h.Handle(t.Context(), jobs.JobContext{Kind: h.Kind, Payload: payload})
		} else {
			err = h.Handle(t.Context(), jobs.JobContext{Kind: h.Kind})
		}
		if err != nil {
			t.Fatalf("handler %s failed: %v", h.ID, err)
		}
	}
	if st.vipSwept != 1 || st.showcaseSwept != 1 || len(st.retriedOrders) != 1 || st.retriedOrders[0] != "ord-retry-99" {
		t.Fatalf("unexpected worker execution counts: vip=%d showcase=%d retried=%v", st.vipSwept, st.showcaseSwept, st.retriedOrders)
	}

	// Disabled storefront runtimecfg skips VIP sweep cleanly.
	wDisabled := &worker.StorefrontWorker{Store: st, RuntimeCfg: disabledCfg{}}
	if _, err := wDisabled.RunVIPSweep(t.Context(), nil); err != nil {
		t.Fatalf("disabled sweep returned err: %v", err)
	}
	if st.vipSwept != 1 {
		t.Fatalf("expected disabled sweep to skip store call, got vipSwept=%d", st.vipSwept)
	}

	// Empty orderId in retry payload returns ErrInvalidInput.
	if err := w.HandleRetryDecorationGrant(t.Context(), []byte(`{"orderId":""}`)); err != api.ErrInvalidInput {
		t.Fatalf("expected ErrInvalidInput for empty orderId, got %v", err)
	}
	_ = time.Second
}
