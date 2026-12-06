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
	burst   int
	at      time.Time
}
type bucketSet struct {
	sync.Mutex
	cfg             Budget
	peerRate        float64
	peerBurst       int
	accountRate     float64
	accountBurst    int
	active          int
	recent          list.List
	entries         map[key]*list.Element
	peerOverflow    *rate.Limiter
	accountOverflow *rate.Limiter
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
		peerRate, peerBurst := b.effectivePeerQuota()
		accountRate, accountBurst := b.effectiveAccountQuota()
		s := &bucketSet{
			cfg:          b,
			peerRate:     peerRate,
			peerBurst:    peerBurst,
			accountRate:  accountRate,
			accountBurst: accountBurst,
		}
		if peerRate > 0 || accountRate > 0 {
			s.entries = make(map[key]*list.Element)
		}
		if peerRate > 0 {
			s.peerOverflow = rate.NewLimiter(rate.Limit(peerRate), peerBurst)
			p.needPeer = true
		}
		if accountRate > 0 {
			s.accountOverflow = rate.NewLimiter(rate.Limit(accountRate), accountBurst)
		}
		p.budgets[class] = s
	}
	return p
}

// limit runs with the class lock held. A full table sends unseen identities
// through a bounded overflow budget rather than evicting live quotas.
func (s *bucketSet) limit(k key, ratePerSec float64, burst int, overflow *rate.Limiter, now time.Time) *rate.Limiter {
	for cleaned := 0; cleaned < 8; cleaned++ {
		e := s.recent.Front()
		if e == nil {
			break
		}
		old := e.Value.(*entry)
		if now.Sub(old.at) < s.cfg.idle || old.limiter.TokensAt(now) < float64(old.burst) {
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
		return overflow
	}
	v := &entry{key: k, limiter: rate.NewLimiter(rate.Limit(ratePerSec), burst), burst: burst, at: now}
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
	d := p.BeginDecision(ctx, c, subject)
	return d.Release, d.Allowed
}

func (p *Policy) BeginDecision(ctx context.Context, c admission.Class, subject admission.Subject) admission.Decision {
	if !known(c) {
		return admission.Decision{Allowed: true, Release: noop}
	}
	s := p.budgets[c]
	if s == nil || (s.peerRate == 0 && s.accountRate == 0 && s.cfg.MaxInFlight == 0) {
		p.observe(ctx, "admission.rate", c, "allowed")
		return admission.Decision{Allowed: true, Release: noop}
	}
	if ctx.Err() != nil {
		p.observe(ctx, "admission.rate", c, "canceled")
		return admission.Decision{Allowed: s.cfg.Mode != "enforce", RetryAfter: time.Second, Release: noop}
	}
	s.Lock()
	reason := "allowed"
	var retryAfter time.Duration
	if s.cfg.MaxInFlight > 0 && s.active >= s.cfg.MaxInFlight {
		reason = "concurrency"
		retryAfter = time.Second
	} else if s.peerRate > 0 || s.accountRate > 0 {
		now := p.now()
		var peerRes, actorRes *rate.Reservation
		allowed := true
		if s.peerRate > 0 {
			from := s.limit(key{peer: p.source(ctx).Peer}, s.peerRate, s.peerBurst, s.peerOverflow, now)
			peerRes = from.ReserveN(now, 1)
			if !peerRes.OK() {
				allowed = false
				retryAfter = max(retryAfter, time.Second)
			} else if d := peerRes.DelayFrom(now); d > 0 {
				allowed = false
				retryAfter = max(retryAfter, d)
			}
		}
		if digest, verified := subject.Key(); verified && s.accountRate > 0 {
			actor := s.limit(key{subject: digest}, s.accountRate, s.accountBurst, s.accountOverflow, now)
			actorRes = actor.ReserveN(now, 1)
			if !actorRes.OK() {
				allowed = false
				retryAfter = max(retryAfter, time.Second)
			} else if d := actorRes.DelayFrom(now); d > 0 {
				allowed = false
				retryAfter = max(retryAfter, d)
			}
		}
		if !allowed {
			// Refund tokens on rejected requests so an account-limited user does not
			// consume shared NAT/campus peer tokens.
			if peerRes != nil {
				peerRes.CancelAt(now)
			}
			if actorRes != nil {
				actorRes.CancelAt(now)
			}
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
	if allow {
		retryAfter = 0
	} else if retryAfter < time.Second {
		retryAfter = time.Second
	}
	return admission.Decision{Allowed: allow, RetryAfter: retryAfter, Release: release}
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
