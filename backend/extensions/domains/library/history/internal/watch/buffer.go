// Package watch coalesces overlapping confirmations for a single daily fact.
package watch

import (
	"context"
	"errors"
	"hash/maphash"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type Observation struct {
	UUID       string
	UID, Video int64
	At         time.Time
}
type Storage interface {
	Write(context.Context, Observation) error
	Shared(context.Context, Observation, func() bool) (bool, error)
	Independent(context.Context) bool
}

const shards = 16
const keysPerShard = 64
const callersPerShard = 256
const waitingPerShard = 64
const maxIdentityBytes = 256

var ErrClosed = errors.New("watch writer is not accepting work")
var ErrFull = errors.New("watch writer is at capacity")

type key struct {
	uuid                   string
	uid, video, start, end int64
}

func (o Observation) Window() (int64, int64) {
	at := o.At
	start := time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, at.Location())
	return start.UnixMilli(), start.AddDate(0, 0, 1).UnixMilli()
}
func day(o Observation) (key, bool) {
	start, end := o.Window()
	k := key{o.UUID, o.UID, o.Video, start, end}
	instant := o.At.UnixMilli()
	return k, len(o.UUID) <= maxIdentityBytes && instant > start && instant < end
}

type flight struct {
	observation Observation
	key         key
	members     int
	started     bool
	done        chan struct{}
	shared      bool
	err         error
}
type shard struct {
	mu             sync.Mutex
	active, closed bool
	users, waiting int
	flights        map[key]*flight
	queue          chan *flight
	space, done    chan struct{}
	io             chan struct{}
}

func (s *shard) signal() {
	if s.waiting > 0 || s.closed {
		close(s.space)
		s.space = make(chan struct{})
	}
}

type Buffer struct {
	observer telemetry.Observer
	storage  Storage
	seed     maphash.Seed
	lanes    [shards]*shard
}

func New(storage Storage, observer telemetry.Observer) *Buffer {
	b := &Buffer{observer: observer, storage: storage, seed: maphash.MakeSeed()}
	for i := range b.lanes {
		b.lanes[i] = &shard{flights: make(map[key]*flight), queue: make(chan *flight, keysPerShard), space: make(chan struct{}), done: make(chan struct{}), io: make(chan struct{}, 1)}
	}
	return b
}
func (b *Buffer) Unit(id string) host.Unit {
	return host.Unit{ID: id, Start: b.start, Quiesce: b.drain}
}
func (b *Buffer) start(ctx context.Context, _ host.ResourceScope, tasks host.TaskScope) error {
	for i, s := range b.lanes {
		s.mu.Lock()
		if s.active || s.closed {
			s.mu.Unlock()
			return ErrClosed
		}
		if err := tasks.Go("watch-"+strconv.Itoa(i), true, func(ctx context.Context) error { return b.run(ctx, s) }); err != nil {
			s.mu.Unlock()
			_ = b.drain(ctx)
			return err
		}
		s.active = true
		s.mu.Unlock()
	}
	return nil
}
func (b *Buffer) drain(ctx context.Context) error {
	for _, s := range b.lanes {
		s.mu.Lock()
		if !s.closed {
			s.closed = true
			close(s.queue)
			s.signal()
		}
		s.mu.Unlock()
	}
	for _, s := range b.lanes {
		s.mu.Lock()
		active := s.active
		s.mu.Unlock()
		if active {
			select {
			case <-s.done:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		s.mu.Lock()
		for s.users > 0 {
			space := s.space
			s.mu.Unlock()
			select {
			case <-space:
			case <-ctx.Done():
				return ctx.Err()
			}
			s.mu.Lock()
		}
		s.mu.Unlock()
	}
	return nil
}
func (b *Buffer) run(ctx context.Context, s *shard) error {
	defer close(s.done)
	for f := range s.queue {
		s.mu.Lock()
		s.signal()
		if f.members == 0 {
			s.mu.Unlock()
			continue
		}
		s.mu.Unlock()
		select {
		case s.io <- struct{}{}:
			s.mu.Lock()
			if f.members == 0 {
				s.mu.Unlock()
				<-s.io
				continue
			}
			f.started = true
			s.mu.Unlock()
			b.active(ctx, 1)
			f.shared, f.err = b.storage.Shared(ctx, f.observation, func() bool {
				s.mu.Lock()
				defer s.mu.Unlock()
				if s.flights[f.key] == f {
					delete(s.flights, f.key)
					s.signal()
				}
				return f.members > 1
			})
			b.active(ctx, -1)
			<-s.io
		case <-ctx.Done():
			f.err = ctx.Err()
		}
		s.mu.Lock()
		if s.flights[f.key] == f {
			delete(s.flights, f.key)
		}
		close(f.done)
		s.signal()
		s.mu.Unlock()
	}
	return nil
}

// Record returns only when the caller is cancelled or a durable write has settled.
// Transaction-bound and day-boundary calls retain their original context.
func (b *Buffer) Record(ctx context.Context, o Observation) (result error) {
	began := time.Now()
	if b.observer != nil {
		defer func() {
			outcome := "ok"
			switch {
			case errors.Is(result, context.Canceled):
				outcome = "canceled"
			case errors.Is(result, context.DeadlineExceeded):
				outcome = "timeout"
			case errors.Is(result, ErrFull):
				outcome = "rejected"
			case errors.Is(result, ErrClosed):
				outcome = "closed"
			case result != nil:
				outcome = "error"
			}
			b.sample(ctx, "settle", outcome, began)
		}()
	}

	k, eligible := day(o)
	s := b.lanes[maphash.Comparable(b.seed, k)%uint64(len(b.lanes))]
	direct := !eligible || b.storage.Independent(ctx)
	s.mu.Lock()
	for {
		if err := ctx.Err(); err != nil {
			s.mu.Unlock()
			return err
		}
		if !s.active || s.closed {
			s.mu.Unlock()
			return ErrClosed
		}
		f := s.flights[k]
		if s.users < callersPerShard && (direct || f != nil || len(s.flights) < keysPerShard && len(s.queue) < cap(s.queue)) {
			s.users++
			if direct {
				s.mu.Unlock()
				b.sample(ctx, "admit", "direct", began)
				err := b.sync(ctx, s, o)
				s.release()
				return err
			}
			leader := f == nil
			if leader {
				k.uuid = strings.Clone(k.uuid)
				o.UUID = k.uuid
				f = &flight{observation: o, key: k, done: make(chan struct{})}
				s.flights[k] = f
				s.queue <- f
			}
			f.members++
			s.mu.Unlock()
			if leader {
				b.sample(ctx, "admit", "enqueued", began)
			} else {
				b.sample(ctx, "admit", "joined", began)
			}
			var err error
			select {
			case <-ctx.Done():
				err = ctx.Err()
			case <-f.done:
				err = ctx.Err()
				if err == nil {
					err = f.err
				}
				if err == nil && !f.shared && !leader {
					err = b.sync(ctx, s, o)
				}
			}
			s.mu.Lock()
			f.members--
			if f.members == 0 && !f.started && s.flights[k] == f {
				delete(s.flights, k)
			}
			s.users--
			s.signal()
			s.mu.Unlock()
			return err
		}
		if s.waiting >= waitingPerShard {
			s.mu.Unlock()
			return ErrFull
		}
		s.waiting++
		space := s.space
		s.mu.Unlock()
		select {
		case <-space:
		case <-ctx.Done():
		}
		s.mu.Lock()
		s.waiting--
	}
}
func (s *shard) release() { s.mu.Lock(); s.users--; s.signal(); s.mu.Unlock() }
func (b *Buffer) sync(ctx context.Context, s *shard, o Observation) error {
	select {
	case s.io <- struct{}{}:
		defer func() { <-s.io }()
	case <-ctx.Done():
		return ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	b.active(ctx, 1)
	defer b.active(ctx, -1)
	return b.storage.Write(ctx, o)
}

func (b *Buffer) sample(ctx context.Context, operation, outcome string, start time.Time) {
	if b.observer == nil {
		return
	}
	defer func() { _ = recover() }()
	b.observer.Record(ctx, telemetry.Sample{Signal: "storage.confirm", Operation: operation, Outcome: outcome, Duration: time.Since(start)})
}
func (b *Buffer) active(ctx context.Context, n int64) {
	if b.observer == nil {
		return
	}
	defer func() { _ = recover() }()
	b.observer.Active(ctx, "storage.confirm", n)
}
