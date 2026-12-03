package telemetry

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/system/telemetry/internal/logging"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/kernel/operation"
)

// LevelBinding ties the policy and startup level to one selected logger. It
// has no public setter. Only the control unit can construct an audited lease.
type LevelBinding struct {
	output *logging.Output
	base   slog.Level
	logger *slog.Logger
}

type LoggerInputs struct {
	Units spi.UnitSink
	Level slog.Level
}

type LoggerOutputs struct {
	Logger       *slog.Logger
	LevelBinding *LevelBinding
}

func BindManaged(in LoggerInputs) (result LoggerOutputs, err error) {
	output := logging.New(os.Stdout, in.Level)
	err = in.Units.Add(host.Unit{ID: "system.telemetry.logger", Init: func(context.Context, host.ResourceScope, host.TaskScope) error {
		output.FreezeOperations()
		return nil
	}})
	if err != nil {
		return LoggerOutputs{}, err
	}
	logger := output.Logger()
	return LoggerOutputs{Logger: logger, LevelBinding: &LevelBinding{output: output, base: in.Level, logger: logger}}, nil
}

type LevelControl interface {
	Available() bool
	Change(context.Context, audit.Reference, string, time.Duration) error
}

type control struct {
	binding  *LevelBinding
	recorder audit.Recorder
	// Serialise operator decisions without holding the expiry lock during I/O.
	commands sync.Mutex
	timers   sync.WaitGroup
	mu       sync.Mutex
	closed   bool
	active   *lease
}

type lease struct {
	timer *time.Timer
	info  operation.Info
}

type ControlInputs struct {
	Units        spi.UnitSink
	LevelBinding *LevelBinding
	Logger       *slog.Logger
	Recorder     audit.Recorder
}

func RegisterControl(in ControlInputs) (controller LevelControl, err error) {
	if in.LevelBinding != nil && in.LevelBinding.logger != in.Logger {
		in.LevelBinding = nil
	}

	c := &control{binding: in.LevelBinding, recorder: in.Recorder}
	err = in.Units.Add(host.Unit{ID: "system.telemetry.control", Init: func(_ context.Context, resources host.ResourceScope, _ host.TaskScope) error {
		return resources.Defer("log level", c.close)
	}})
	if err != nil {
		return nil, err
	}
	return c, nil
}
func (c *control) Available() bool { return c.binding != nil && c.recorder != nil }

func operationLevel(value string) (audit.Action, slog.Level, bool) {
	switch value {
	case "debug":
		return audit.Define("telemetry.level.debug"), slog.LevelDebug, true
	case "info":
		return audit.Define("telemetry.level.info"), slog.LevelInfo, true
	case "warn":
		return audit.Define("telemetry.level.warn"), slog.LevelWarn, true
	case "error":
		return audit.Define("telemetry.level.error"), slog.LevelError, true
	case "reset":
		return audit.Define("telemetry.level.reset"), 0, true
	}
	return audit.Action{}, 0, false
}
func (c *control) Change(ctx context.Context, actor audit.Reference, value string, ttl time.Duration) error {
	if !c.Available() {
		return audit.ErrDisabled
	}
	action, level, ok := operationLevel(value)
	if !ok || actor.String() == "" || (value == "reset" && ttl != 0) || (value != "reset" && (ttl <= 0 || ttl > time.Hour)) {
		return errors.New("invalid log level lease")
	}
	c.commands.Lock()
	defer c.commands.Unlock()
	if c.closed {
		return errors.New("log control closed")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	info := operation.Info{Owner: "system.telemetry.control", Name: "change", CorrelationID: operation.NewCorrelationID()}
	ctx = operation.With(ctx, info)
	event := audit.Event{Action: action, Actor: actor, Outcome: audit.Allowed}
	if err := audit.Confirm(ctx, c.recorder, event); err != nil {
		return err
	}
	c.mu.Lock()
	c.stopLease()
	if value == "reset" {
		level = c.binding.base
	}
	_ = c.binding.output.SetLevel(level)
	if value != "reset" {
		l := &lease{info: info}
		c.active = l
		c.timers.Add(1)
		l.timer = time.AfterFunc(ttl, func() { defer c.timers.Done(); c.expire(l) })
	}
	c.mu.Unlock()
	event.Outcome = audit.Succeeded
	if err := audit.Confirm(ctx, c.recorder, event); err != nil {
		c.mu.Lock()
		c.stopLease()
		_ = c.binding.output.SetLevel(c.binding.base)
		c.mu.Unlock()
		return err
	}
	return nil
}

// stopLease requires mu. Each timer releases its slot exactly once.
func (c *control) stopLease() {
	if c.active != nil {
		if c.active.timer.Stop() {
			c.timers.Done()
		}
		c.active = nil
	}
}
func (c *control) expire(l *lease) {
	c.mu.Lock()
	if c.active != l {
		c.mu.Unlock()
		return
	}
	c.active = nil
	_ = c.binding.output.SetLevel(c.binding.base)
	c.mu.Unlock()
	ctx := operation.With(context.Background(), l.info)
	audit.Emit(ctx, c.recorder, audit.Event{Action: audit.Define("telemetry.level.expire"), Outcome: audit.Succeeded})
}
func (c *control) close(ctx context.Context) error {
	c.commands.Lock()
	defer c.commands.Unlock()
	c.mu.Lock()
	c.closed = true
	l := c.active
	if l != nil {
		c.stopLease()
		_ = c.binding.output.SetLevel(c.binding.base)
	}
	c.mu.Unlock()
	c.timers.Wait()
	if l != nil {
		return audit.Confirm(operation.With(ctx, l.info), c.recorder, audit.Event{Action: audit.Define("telemetry.level.restore"), Outcome: audit.Succeeded})
	}
	return nil
}
