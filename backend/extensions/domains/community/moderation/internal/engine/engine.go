// Package engine implements the domain orchestration for site-wide tiered sensitive
// words hot-reload, priority moderation queue with atomic lease locks & QA sampling,
// full-scenario user reports, fine-grained capability guards, credit score & appeals,
// crowdsourced Discipline Jury, and Community Notes bridging consensus.
package engine

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realtime"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/internal/registry"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

const (
	sensitiveWordsReloadChannel = "moderation:sensitive-words:reload"
	reloadSubscribeTimeout      = 5 * time.Second
)

// Options configures a moderation engine Service instance.
type Options struct {
	Store         api.Store
	Targets       *registry.Registry
	Reloader      contentfilter.Reloader
	Checker       contentfilter.Checker
	Broker        realtime.Broker
	Notifications NotificationInbox
	RuntimeCfg    runtimecfg.Reader
	Accounts      AccountDirectory
	Audit         audit.Recorder
	Clock         clock.Source
	Random        io.Reader
	Logger        *slog.Logger
}

// Service implements api.Engine across all seven moderation & governance capabilities.
type Service struct {
	store         api.Store
	targets       *registry.Registry
	reloader      contentfilter.Reloader
	checker       contentfilter.Checker
	broker        realtime.Broker
	notifications NotificationInbox
	runtimeCfg    runtimecfg.Reader
	accounts      AccountDirectory
	audit         audit.Recorder
	clock         clock.Source
	random        io.Reader
	logger        *slog.Logger
}

// New constructs a moderation Service.
func New(opts Options) *Service {
	targets := opts.Targets
	if targets == nil {
		targets = registry.NewTargets().Seal()
	}
	return &Service{
		store:         opts.Store,
		targets:       targets,
		reloader:      opts.Reloader,
		checker:       opts.Checker,
		broker:        opts.Broker,
		notifications: opts.Notifications,
		runtimeCfg:    opts.RuntimeCfg,
		accounts:      opts.Accounts,
		audit:         opts.Audit,
		clock:         opts.Clock,
		random:        opts.Random,
		logger:        opts.Logger,
	}
}

// Unit returns the supervised host.Unit that loads active sensitive words into
// contentfilter.reloader@1 during Init and subscribes to cross-replica hot-reload
// invalidation events on optional realtime.broker@1 during Start.
func (s *Service) Unit(id string) host.Unit {
	return host.Unit{
		ID: id,
		Init: func(ctx context.Context, _ host.ResourceScope, _ host.TaskScope) error {
			if s.reloader == nil || s.store == nil {
				return nil
			}
			if err := s.ReloadSensitiveWords(ctx); err != nil {
				if s.logger != nil {
					s.logger.Warn("moderation initial sensitive word reload failed", "error", err)
				}
				return err
			}
			return nil
		},
		Start: func(ctx context.Context, res host.ResourceScope, _ host.TaskScope) error {
			if s.broker == nil || s.reloader == nil || s.store == nil {
				return nil
			}
			unsub, err := s.broker.Subscribe(ctx, sensitiveWordsReloadChannel, func(subCtx context.Context, _ []byte) {
				reloadCtx, cancel := context.WithTimeout(subCtx, reloadSubscribeTimeout)
				defer cancel()
				if err := s.ReloadSensitiveWords(reloadCtx); err != nil && s.logger != nil {
					s.logger.Warn("moderation broker-triggered sensitive word reload failed", "error", err)
				}
			})
			if err != nil {
				return err
			}
			return res.Defer("moderation-sensitive-words-unsub", func(context.Context) error {
				unsub()
				return nil
			})
		},
	}
}

func (s *Service) settings(ctx context.Context) config.Settings {
	return config.Load(ctx, s.runtimeCfg)
}

func (s *Service) nowMillis(explicit int64) int64 {
	if explicit > 0 {
		return explicit
	}
	return clock.Now(s.clock).UnixMilli()
}

func (s *Service) randFloat64() float64 {
	src := s.random
	if src == nil {
		src = rand.Reader
	}
	var buf [8]byte
	if _, err := io.ReadFull(src, buf[:]); err != nil {
		return 0.5
	}
	// Uniform float64 in [0.0, 1.0) using 53 bits of precision.
	v := binary.BigEndian.Uint64(buf[:]) >> 11
	return float64(v) / float64(uint64(1)<<53)
}

func (s *Service) randIntn(n int) int {
	if n <= 1 {
		return 0
	}
	src := s.random
	if src == nil {
		src = rand.Reader
	}
	var buf [8]byte
	if _, err := io.ReadFull(src, buf[:]); err != nil {
		return 0
	}
	return int(binary.BigEndian.Uint64(buf[:]) % uint64(n))
}

func (s *Service) sendSystemNotice(ctx context.Context, recipientID, eventType, actorID string, actorUID int64, targetKind, targetID, title, summary, linkPath string) {
	if s.notifications == nil || strings.TrimSpace(recipientID) == "" {
		return
	}
	if err := s.notifications.Notify(ctx, NoticeEvent{
		RecipientAccountID: strings.TrimSpace(recipientID),
		Category:           "system",
		EventType:          eventType,
		ActorAccountID:     strings.TrimSpace(actorID),
		ActorUID:           actorUID,
		TargetKind:         targetKind,
		TargetID:           targetID,
		Title:              title,
		Summary:            summary,
		LinkPath:           linkPath,
		Priority:           "critical",
	}); err != nil && s.logger != nil {
		s.logger.Warn("moderation notification delivery failed", "eventType", eventType, "recipient", recipientID, "error", err)
	}
}

// EvaluateCapabilityGuard builds the sessionguard.capability-guard@1 function backed by Store.
func EvaluateCapabilityGuard(st api.Store, clk clock.Source) access.CapabilityGuard {
	return func(ctx context.Context, accountID, capability string) (access.CapabilityDecision, error) {
		if st == nil || strings.TrimSpace(accountID) == "" || strings.TrimSpace(capability) == "" {
			return access.CapabilityDecision{Allowed: true}, nil
		}
		capNorm := strings.ToLower(strings.TrimSpace(capability))
		now := clock.Now(clk).UnixMilli()
		r, found, err := st.GetActiveCapabilityRestriction(ctx, strings.TrimSpace(accountID), capNorm, now)
		if err != nil {
			return access.CapabilityDecision{}, err
		}
		if !found || !r.IsActiveAt(now) {
			return access.CapabilityDecision{Allowed: true}, nil
		}
		return access.CapabilityDecision{
			Allowed:   false,
			Reason:    r.Reason,
			ExpiresAt: r.ExpiresAt,
		}, nil
	}
}
