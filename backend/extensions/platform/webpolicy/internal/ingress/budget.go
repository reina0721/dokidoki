package ingress

import (
	"container/list"
	"context"
	"net/netip"
	"sync"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"golang.org/x/time/rate"
)

type Policy struct {
	cfg      Settings
	scope    admission.SourceScope
	budgets  map[admission.Class]*bucketSet
	needPeer bool
	observer telemetry.Observer
	now      func() time.Time
}

// An absent peer shares the same fallback bucket. Subject and peer keys
// occupy separate namespaces even when both are derived from one request.
type key struct {
	peer    netip.Addr
	subject [32]byte
}
type entry struct {
	key     key
	limiter *rate.Limiter
	at      time.Time
}
type bucketSet struct {
	sync.Mutex
	cfg      Budget
	active   int
	recent   list.List
	entries  map[key]*list.Element
	overflow *rate.Limiter
}

func New(cfg Settings, observer telemetry.Observer) *Policy {
	return NewWithClock(cfg, observer, nil)
}
func NewWithClock(cfg Settings, observer telemetry.Observer, source clock.Source) *Policy {
	now := time.Now
	if source != nil {
		now = source.Now
	}
	p := &Policy{cfg: cfg, scope: admission.NewSourceScope(), observer: observer, now: now, budgets: make(map[admission.Class]*bucketSet)}
	for class, b := range cfg.budgets {
		s := &bucketSet{cfg: b}
		if b.RatePerSecond > 0 {
			s.entries = make(map[key]*list.Element)
			s.overflow = rate.NewLimiter(rate.Limit(b.RatePerSecond), b.Burst)
			p.needPeer = true
		}
		p.budgets[class] = s
	}
	return p
}

// limit runs with the class lock held. A full table sends unseen identities
// through one bounded overflow budget rather than evicting live quotas.
func (s *bucketSet) limit(k key, now time.Time) *rate.Limiter {
	for cleaned := 0; cleaned < 8; cleaned++ {
		e := s.recent.Front()
		if e == nil {
			break
		}
		old := e.Value.(*entry)
		if now.Sub(old.at) < s.cfg.idle || old.limiter.TokensAt(now) < float64(s.cfg.Burst) {
			break
		}
		delete(s.entries, old.key)
		s.recent.Remove(e)
	}
	if e := s.entries[k]; e != nil {
		s.recent.MoveToBack(e)
		v := e.Value.(*entry)
		v.at = now
		return v.limiter
	}
	if len(s.entries) == s.cfg.MaxKeys {
		return s.overflow
	}
	v := &entry{key: k, limiter: rate.NewLimiter(rate.Limit(s.cfg.RatePerSecond), s.cfg.Burst), at: now}
	s.entries[k] = s.recent.PushBack(v)
	return v.limiter
}

func (p *Policy) observe(ctx context.Context, signal string, c admission.Class, outcome string) {
	if p.observer != nil {
		p.observer.Record(ctx, telemetry.Sample{Signal: signal, Operation: string(c), Outcome: outcome})
	}
}
func noop() {}

func (p *Policy) Begin(ctx context.Context, c admission.Class, subject admission.Subject) (func(), bool) {
	switch c {
	case admission.Login, admission.Register, admission.Mail, admission.Signing:
	default:
		return noop, true
	}
	s := p.budgets[c]
	if s == nil || s.cfg.RatePerSecond == 0 && s.cfg.MaxInFlight == 0 {
		p.observe(ctx, "admission.rate", c, "allowed")
		return noop, true
	}
	if ctx.Err() != nil {
		p.observe(ctx, "admission.rate", c, "canceled")
		return noop, s.cfg.Mode != "enforce"
	}
	s.Lock()
	reason := "allowed"
	if s.cfg.MaxInFlight > 0 && s.active >= s.cfg.MaxInFlight {
		reason = "concurrency"
	} else if s.cfg.RatePerSecond > 0 {
		now := p.now()
		from := s.limit(key{peer: p.source(ctx).Peer}, now)
		allowed := from.AllowN(now, 1)
		if digest, verified := subject.Key(); verified {
			actor := s.limit(key{subject: digest}, now)
			if actor != from && !actor.AllowN(now, 1) {
				allowed = false
			}
		}
		if !allowed {
			reason = "rate"
		}
	}
	allow := reason == "allowed" || s.cfg.Mode != "enforce"
	var release func() = noop
	if allow && s.cfg.MaxInFlight > 0 {
		s.active++
		release = sync.OnceFunc(func() { s.Lock(); s.active--; s.Unlock() })
	}
	s.Unlock()
	if allow && reason != "allowed" {
		reason = "would_" + reason
	}
	p.observe(ctx, "admission.rate", c, reason)
	return release, allow
}

func (p *Policy) AllowOrigin(ctx context.Context, c admission.Class) bool {
	if !known(c) {
		return true
	}
	reason := "cross"
	switch p.source(ctx).Origin {
	case admission.AbsentOrigin:
		reason = "absent"
	case admission.TrustedOrigin:
		reason = "trusted"
	}
	allow := reason != "cross" || !p.cfg.enforce[c]
	if allow && reason == "cross" {
		reason = "would_cross"
	}
	p.observe(ctx, "admission.origin", c, reason)
	return allow
}
