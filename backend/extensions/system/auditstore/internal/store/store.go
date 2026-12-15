package store

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/quota"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
)

const (
	DefaultRetentionDays   = 180
	DefaultJournalCapacity = 10000
	LogicalAuditRole       = "audit"
)

type Settings struct {
	Destination string
	Journal     string
	Days        int
	Capacity    int
}

type destination interface {
	put(context.Context, audit.Fact) error
}

type prunableDestination interface {
	pruneExpired(context.Context)
}

type Store struct {
	clock         clock.Source
	requests      chan journalRequest
	admitted      chan struct{}
	closed        chan struct{}
	observer      telemetry.Observer
	settings      Settings
	log           *slog.Logger
	mu            sync.RWMutex
	enabled       atomic.Bool
	primary       destination
	journal       *journal
	objects       objectstore.Store
	asyncPolicy   func() quota.AsyncPolicy
	wake          chan struct{}
	problem       atomic.Uint32
	replayProblem atomic.Bool
}

func New(cfg Settings, log *slog.Logger, observer telemetry.Observer) *Store {
	return NewWithClock(cfg, log, observer, nil)
}

func NewWithClock(cfg Settings, log *slog.Logger, observer telemetry.Observer, source clock.Source) *Store {
	return &Store{
		clock:    source,
		settings: cfg,
		log:      log,
		observer: observer,
		wake:     make(chan struct{}, 1),
		requests: make(chan journalRequest),
		admitted: make(chan struct{}, 32),
		closed:   make(chan struct{}),
	}
}

// WithArchiver attaches optional object storage and dynamic ILM policy for .jsonl.zst cold archiving.
func (s *Store) WithArchiver(objects objectstore.Store, policy func() quota.AsyncPolicy) *Store {
	s.objects = objects
	s.asyncPolicy = policy
	return s
}

// Enable marks the store active for engine-agnostic DataStore audit persistence.
func (s *Store) Enable() { s.enabled.Store(true) }

// Enabled reports the instance's configured policy without allocating a fact.
func (s *Store) Enabled() bool { return s.enabled.Load() }

// Open initializes engine-agnostic audit persistence over ds.
// When AUDIT_JOURNAL_PATH is configured, the private local fallback journal is also opened.
func (s *Store) Open(_ context.Context, ds datastore.Store) error {
	dest, err := setupDatastore(ds, s.settings, s.clock)
	if err != nil {
		return err
	}
	dest.objects = s.objects
	dest.asyncPolicy = s.asyncPolicy
	var j *journal
	if s.settings.Journal != "" {
		cfg := s.settings
		allowRoleRebind := false
		if strings.TrimSpace(cfg.Destination) == "" {
			cfg.Destination = LogicalAuditRole
			allowRoleRebind = true
		}
		if cfg.Capacity <= 0 {
			cfg.Capacity = DefaultJournalCapacity
		}
		j, err = openJournalWithMode(cfg, allowRoleRebind)
		if err != nil {
			return err
		}
	}
	s.mu.Lock()
	s.primary, s.journal = dest, j
	s.enabled.Store(true)
	s.mu.Unlock()
	return nil
}

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.primary == nil && s.journal == nil {
		return nil
	}
	select {
	case <-s.closed:
	default:
		close(s.closed)
	}
	var err error
	if s.journal != nil {
		err = s.journal.db.Close()
	}
	s.journal, s.primary = nil, nil
	if err != nil {
		return errJournal
	}
	return nil
}

func (s *Store) alarm(ctx context.Context, state uint32) {
	if state == 0 {
		s.problem.Store(0)
		return
	}
	bit := uint32(1) << (state - 1)
	if s.problem.Or(bit)&bit != 0 || s.log == nil {
		return
	}
	switch state {
	case 1:
		s.log.WarnContext(ctx, "audit fact queued")
	case 2:
		s.log.ErrorContext(ctx, "audit journal full")
	case 3:
		s.log.ErrorContext(ctx, "audit persistence unavailable")
	}
}

func (s *Store) Store(ctx context.Context, f audit.Fact) error {
	if !s.Enabled() {
		return audit.ErrDisabled
	}
	outcome := "unconfirmed"
	if s.observer != nil {
		started := time.Now()
		defer func() {
			s.observe(ctx, telemetry.Sample{Signal: "audit.delivery", Operation: "persist", Outcome: outcome, Duration: time.Since(started)})
		}()
	}
	if !f.Valid() {
		s.alarm(ctx, 3)
		return audit.ErrUnconfirmed
	}
	f.OccurredAt = f.OccurredAt.UTC()
	if !s.mu.TryRLock() {
		s.alarm(ctx, 3)
		return audit.ErrUnconfirmed
	}
	defer s.mu.RUnlock()
	if s.primary == nil {
		s.alarm(ctx, 3)
		return audit.ErrUnconfirmed
	}

	budget, cancel := context.WithTimeout(ctx, 750*time.Millisecond)
	err := s.primary.put(budget, f)
	cancel()
	if err == nil {
		outcome = "confirmed"
		s.alarm(ctx, 0)
		return nil
	}
	if errors.Is(err, errConflict) || s.journal == nil {
		s.alarm(ctx, 3)
		return audit.ErrUnconfirmed
	}
	if err = s.submit(ctx, journalRequest{fact: f}); err != nil {
		if errors.Is(err, errFull) {
			outcome = "capacity"
			s.alarm(ctx, 2)
		} else {
			s.alarm(ctx, 3)
		}
		return audit.ErrUnconfirmed
	}
	outcome = "queued"
	s.alarm(ctx, 1)
	return nil
}

func (s *Store) observe(ctx context.Context, sample telemetry.Sample) {
	// Observation cannot revoke a durable receipt or stop the replay worker.
	defer func() { _ = recover() }()
	s.observer.Record(ctx, sample)
}
