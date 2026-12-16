package credentials

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"golang.org/x/crypto/argon2"
)

const (
	DefaultArgonTime           uint32        = 3
	DefaultArgonMemory         uint32        = 64 * 1024 // 64 MiB
	DefaultArgonThreads        uint8         = 2
	DefaultPasswordWaitTimeout time.Duration = 50 * time.Millisecond
	argonKeyLen                uint32        = 32
	argonSaltLen                             = 16
)

// DefaultPasswordMaxInFlight bounds concurrent 64 MiB Argon2id evaluations when
// ACCOUNTS_PASSWORD_MAX_IN_FLIGHT is unset so login bursts cannot OOM the host.
func DefaultPasswordMaxInFlight() int {
	return max(4, runtime.GOMAXPROCS(0)*2)
}

// PasswordSettings configures Argon2id work parameters and concurrency limits.
type PasswordSettings struct {
	MemoryKiB   uint32
	Time        uint32
	Threads     uint8
	MaxInFlight int
	WaitTimeout time.Duration
}

type Passwords struct {
	memoryKiB   uint32
	time        uint32
	threads     uint8
	permits     chan struct{}
	waitTimeout time.Duration
	observer    telemetry.Observer
}

func NewPasswords(cfg PasswordSettings, observer telemetry.Observer) (*Passwords, error) {
	if cfg.MemoryKiB == 0 {
		cfg.MemoryKiB = DefaultArgonMemory
	}
	if cfg.Time == 0 {
		cfg.Time = DefaultArgonTime
	}
	if cfg.Threads == 0 {
		cfg.Threads = DefaultArgonThreads
	}
	if cfg.MemoryKiB < 1024 || cfg.MemoryKiB > 1024*1024 {
		return nil, &config.FieldError{Field: "ACCOUNTS_PASSWORD_MEMORY_KIB"}
	}
	if cfg.Time < 1 || cfg.Time > 32 {
		return nil, &config.FieldError{Field: "ACCOUNTS_PASSWORD_TIME"}
	}
	if cfg.Threads < 1 || cfg.Threads > 16 {
		return nil, &config.FieldError{Field: "ACCOUNTS_PASSWORD_THREADS"}
	}
	if cfg.MaxInFlight < 0 {
		return nil, &config.FieldError{Field: "ACCOUNTS_PASSWORD_MAX_IN_FLIGHT"}
	}
	waitTimeout := cfg.WaitTimeout
	if waitTimeout == 0 {
		waitTimeout = DefaultPasswordWaitTimeout
	}
	p := &Passwords{
		memoryKiB:   cfg.MemoryKiB,
		time:        cfg.Time,
		threads:     cfg.Threads,
		waitTimeout: waitTimeout,
		observer:    observer,
	}
	if cfg.MaxInFlight > 0 {
		p.permits = make(chan struct{}, cfg.MaxInFlight)
	}
	return p, nil
}

func noop() {}

func (p *Passwords) acquirePermit(ctx context.Context) (func(), error) {
	if p == nil || p.permits == nil {
		return noop, nil
	}
	if err := ctx.Err(); err != nil {
		return noop, err
	}
	select {
	case p.permits <- struct{}{}:
		return func() { <-p.permits }, nil
	default:
	}
	if p.waitTimeout <= 0 {
		return noop, ErrPasswordBusy
	}
	timer := time.NewTimer(p.waitTimeout)
	defer timer.Stop()
	select {
	case p.permits <- struct{}{}:
		return func() { <-p.permits }, nil
	case <-ctx.Done():
		return noop, ctx.Err()
	case <-timer.C:
		return noop, ErrPasswordBusy
	}
}

// ReserveHash holds one shared slot across proof consumption and password hashing.
func (p *Passwords) ReserveHash(ctx context.Context) (*Passwords, func(), error) {
	if p == nil || p.permits == nil {
		return p, noop, nil
	}
	release, err := p.acquirePermit(ctx)
	if err != nil {
		if p.observer != nil {
			outcome := "busy"
			switch {
			case errors.Is(err, context.Canceled):
				outcome = "canceled"
			case errors.Is(err, context.DeadlineExceeded):
				outcome = "timeout"
			}
			p.observer.Record(ctx, telemetry.Sample{Signal: "password.work", Operation: "hash", Outcome: outcome})
		}
		return nil, noop, err
	}
	return &Passwords{memoryKiB: p.memoryKiB, time: p.time, threads: p.threads, observer: p.observer}, release, nil
}

// ErrPasswordBusy signals that Argon2id concurrency slots remained saturated past the bounded wait deadline.
var ErrPasswordBusy = errors.New("account password work capacity reached")

var errBusy = ErrPasswordBusy

func (p *Passwords) params() (uint32, uint32, uint8) {
	if p == nil || p.memoryKiB == 0 {
		return DefaultArgonMemory, DefaultArgonTime, DefaultArgonThreads
	}
	return p.memoryKiB, p.time, p.threads
}

// Hash hashes a plaintext password with Argon2id (rejecting empty or >1024-byte inputs).
func (p *Passwords) Hash(ctx context.Context, value string) (string, error) {
	if value == "" {
		return "", ErrPasswordEmpty
	}
	if len(value) > MaxPasswordBytes {
		return "", ErrPasswordTooLong
	}
	mem, iterations, threads := p.params()
	var encoded string
	err := p.work(ctx, "hash", func() error {
		var salt [argonSaltLen]byte
		if _, err := rand.Read(salt[:]); err != nil {
			return err
		}
		key := argon2.IDKey([]byte(value), salt[:], iterations, mem, threads, argonKeyLen)
		encoded = fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
			argon2.Version, mem, iterations, threads,
			base64.RawStdEncoding.EncodeToString(salt[:]),
			base64.RawStdEncoding.EncodeToString(key),
		)
		return nil
	})
	if err != nil {
		return "", err
	}
	return encoded, nil
}

// Compare verifies a plaintext password against an Argon2id PHC string in constant time.
func (p *Passwords) Compare(ctx context.Context, stored, value string) error {
	if value == "" || len(value) > MaxPasswordBytes {
		return ErrPasswordMismatch
	}
	return p.work(ctx, "compare", func() error {
		mem, iterations, threads, salt, expected, err := parseArgon2id(stored)
		if err != nil {
			return ErrPasswordMismatch
		}
		actual := argon2.IDKey([]byte(value), salt, iterations, mem, threads, uint32(len(expected)))
		if subtle.ConstantTimeCompare(actual, expected) != 1 {
			return ErrPasswordMismatch
		}
		return nil
	})
}

var dummyArgonSalt = [argonSaltLen]byte{0x44, 0x6f, 0x6b, 0x69, 0x44, 0x6f, 0x6b, 0x69, 0x44, 0x75, 0x6d, 0x6d, 0x79, 0x53, 0x61, 0x6c}

// DummyCompare performs constant-time Argon2id work when an account identifier is absent
// to eliminate timing side-channels that reveal account existence. It returns ErrPasswordBusy
// or context cancellation errors when concurrency slots are saturated so overload responses
// remain indistinguishable between existing and missing identifiers.
func (p *Passwords) DummyCompare(ctx context.Context, value string) error {
	if value == "" || len(value) > MaxPasswordBytes {
		return nil
	}
	mem, iterations, threads := p.params()
	err := p.work(ctx, "compare", func() error {
		_ = argon2.IDKey([]byte(value), dummyArgonSalt[:], iterations, mem, threads, argonKeyLen)
		return ErrPasswordMismatch
	})
	if errors.Is(err, ErrPasswordMismatch) {
		return nil
	}
	return err
}

func parseArgon2id(encoded string) (mem, iterations uint32, threads uint8, salt, hash []byte, err error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return 0, 0, 0, nil, nil, errors.New("unsupported hash format")
	}
	if parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return 0, 0, 0, nil, nil, errors.New("unsupported argon2 version")
	}
	var m64, t64, p64 uint64
	for param := range strings.SplitSeq(parts[3], ",") {
		k, v, ok := strings.Cut(param, "=")
		if !ok {
			return 0, 0, 0, nil, nil, errors.New("malformed argon2 params")
		}
		n, perr := strconv.ParseUint(v, 10, 32)
		if perr != nil || n == 0 {
			return 0, 0, 0, nil, nil, errors.New("invalid argon2 param value")
		}
		switch k {
		case "m":
			m64 = n
		case "t":
			t64 = n
		case "p":
			p64 = n
		default:
			return 0, 0, 0, nil, nil, errors.New("unknown argon2 param")
		}
	}
	if m64 == 0 || t64 == 0 || p64 == 0 || p64 > 255 {
		return 0, 0, 0, nil, nil, errors.New("incomplete argon2 params")
	}
	salt, err = base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return 0, 0, 0, nil, nil, errors.New("invalid argon2 salt")
	}
	hash, err = base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(hash) == 0 {
		return 0, 0, 0, nil, nil, errors.New("invalid argon2 digest")
	}
	return uint32(m64), uint32(t64), uint8(p64), salt, hash, nil
}

func (p *Passwords) work(ctx context.Context, op string, run func() error) (err error) {
	if p != nil && p.observer != nil {
		start := time.Now()
		defer func() {
			outcome := "ok"
			switch {
			case err == context.Canceled:
				outcome = "canceled"
			case err == context.DeadlineExceeded:
				outcome = "timeout"
			case err == errBusy:
				outcome = "busy"
			case err == ErrPasswordMismatch:
				outcome = "mismatch"
			case err != nil:
				outcome = "error"
			}
			p.observer.Record(ctx, telemetry.Sample{Signal: "password.work", Operation: op, Outcome: outcome, Duration: time.Since(start)})
		}()
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if p != nil && p.permits != nil {
		release, acquireErr := p.acquirePermit(ctx)
		if acquireErr != nil {
			return acquireErr
		}
		defer release()
	}
	if p != nil && p.observer != nil {
		p.observer.Active(ctx, "password.work", 1)
		defer p.observer.Active(ctx, "password.work", -1)
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	err = run()
	if canceled := ctx.Err(); canceled != nil {
		return canceled
	}
	return err
}
