package telemetry

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/extensions/system/telemetry/internal/logging"
	"github.com/reina0721/dokidoki/backend/kernel/operation"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"
)

func TestControlTargetsOnlyTheSelectedLogger(t *testing.T) {
	var target unitSink
	bound, err := BindManaged(LoggerInputs{Units: &target, Level: slog.LevelWarn})
	logger, binding := bound.Logger, bound.LevelBinding
	if err != nil {
		t.Fatal(err)
	}
	foreign := slog.New(slog.NewJSONHandler(io.Discard, nil))
	for _, b := range []*LevelBinding{nil, binding} {
		ctl, err := RegisterControl(ControlInputs{Units: &target, LevelBinding: b, Logger: foreign, Recorder: &recordLog{}})
		if err != nil || ctl.Available() {
			t.Fatal("an unselected or missing logger accepted level changes")
		}
		if err = ctl.Change(t.Context(), audit.Ref("operator", "fixture"), "debug", time.Hour); err != audit.ErrDisabled {
			t.Fatal("missing disabled decision")
		}
	}
	if logger.Enabled(t.Context(), slog.LevelDebug) {
		t.Fatal("inactive built-in logger was modified")
	}
}

type auditCall struct {
	action, correlation string
	outcome             audit.Outcome
	actor               audit.Reference
}
type recordLog struct {
	mu     sync.Mutex
	facts  []auditCall
	deny   audit.Outcome
	expiry chan struct{}
}

func (r *recordLog) Record(ctx context.Context, event audit.Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if event.Outcome == r.deny {
		return errors.New("journal unavailable")
	}
	info, _ := operation.From(ctx)
	r.facts = append(r.facts, auditCall{event.Action.String(), info.CorrelationID, event.Outcome, event.Actor})
	if event.Action.String() == "telemetry.level.expire" {
		close(r.expiry)
	}
	return nil
}
func TestAuditedLeaseExpiryRollbackAndIsolation(t *testing.T) {
	base := logging.New(io.Discard, slog.LevelWarn)
	other := logging.New(io.Discard, slog.LevelWarn)
	records := &recordLog{expiry: make(chan struct{})}
	c := &control{binding: &LevelBinding{output: base, base: slog.LevelWarn}, recorder: records}
	actor := audit.Ref("operator", "private-client-cert")
	ctx := t.Context()
	if err := c.Change(ctx, audit.Reference{}, "debug", time.Second); err == nil {
		t.Fatal("anonymous control")
	}
	records.deny = audit.Allowed
	if err := c.Change(ctx, actor, "debug", time.Second); err == nil || base.Logger().Enabled(ctx, slog.LevelDebug) {
		t.Fatal("unaudited change")
	}
	records.deny = ""
	if err := c.Change(ctx, actor, "debug", time.Hour); err != nil {
		t.Fatal(err)
	}
	if !base.Logger().Enabled(ctx, slog.LevelDebug) || other.Logger().Enabled(ctx, slog.LevelDebug) {
		t.Fatal("instance isolation")
	}
	if err := c.Change(ctx, actor, "info", 35*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	select {
	case <-records.expiry:
	case <-time.After(2 * time.Second):
		t.Fatal("missing automatic expiry")
	}
	if base.Logger().Enabled(ctx, slog.LevelInfo) {
		t.Fatal("startup level not restored")
	}
	records.mu.Lock()
	if len(records.facts) != 5 || records.facts[2].correlation != records.facts[4].correlation || records.facts[0].actor != actor || records.facts[4].actor.String() != "" {
		t.Fatal("wrong expiry provenance")
	}
	records.mu.Unlock()
	records.deny = audit.Succeeded
	if err := c.Change(ctx, actor, "debug", time.Hour); err == nil || base.Logger().Enabled(ctx, slog.LevelDebug) {
		t.Fatal("unconfirmed completion left debug on")
	}
	records.deny = ""
	if err := c.Change(ctx, actor, "debug", time.Hour); err != nil {
		t.Fatal(err)
	}
	if err := c.close(ctx); err != nil || base.Logger().Enabled(ctx, slog.LevelDebug) {
		t.Fatal("close left override active")
	}
	if err := c.Change(ctx, actor, "debug", time.Second); err == nil {
		t.Fatal("control after close")
	}
}
