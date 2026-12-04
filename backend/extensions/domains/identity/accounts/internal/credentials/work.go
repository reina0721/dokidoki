package credentials

import (
	"context"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"golang.org/x/crypto/bcrypt"
)

const DefaultCost = 8

type PasswordSettings struct{ Cost, MaxInFlight int }
type Passwords struct {
	cost     int
	permits  chan struct{}
	observer telemetry.Observer
}

func NewPasswords(cfg PasswordSettings, observer telemetry.Observer) (*Passwords, error) {
	if cfg.Cost == 0 {
		cfg.Cost = DefaultCost
	}
	if cfg.Cost < bcrypt.MinCost || cfg.Cost > bcrypt.MaxCost {
		return nil, &config.FieldError{Field: "ACCOUNTS_BCRYPT_COST"}
	}
	if cfg.MaxInFlight < 0 {
		return nil, &config.FieldError{Field: "ACCOUNTS_BCRYPT_MAX_IN_FLIGHT"}
	}
	p := &Passwords{cost: cfg.Cost, observer: observer}
	if cfg.MaxInFlight > 0 {
		p.permits = make(chan struct{}, cfg.MaxInFlight)
	}
	return p, nil
}

func noop() {}

// ReserveHash holds one shared slot across proof consumption and the dependent
// password work. Rejecting overload after consuming a one-use proof would force
// the caller to request another code. The scoped view is used only by its owner.
func (p *Passwords) ReserveHash(ctx context.Context) (*Passwords, func(), error) {
	if p == nil || p.permits == nil {
		return p, noop, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, noop, err
	}
	select {
	case p.permits <- struct{}{}:
		return &Passwords{cost: p.cost, observer: p.observer}, func() { <-p.permits }, nil
	default:
		if p.observer != nil {
			p.observer.Record(ctx, telemetry.Sample{Signal: "credential.password", Operation: "hash", Outcome: "busy"})
		}
		return nil, noop, errBusy
	}
}

var errBusy = errors.New("account password work capacity reached")

// A nil receiver preserves standalone constructors and their historical cost.
// Every release consumer of a configured provider shares its instance's slots.
func (p *Passwords) Hash(ctx context.Context, value string) (string, error) {
	cost := DefaultCost
	if p != nil && p.cost != 0 {
		cost = p.cost
	}
	var hash []byte
	err := p.work(ctx, "hash", func() error {
		var err error
		hash, err = bcrypt.GenerateFromPassword(PasswordBytes(value), cost)
		return err
	})
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

func (p *Passwords) Compare(ctx context.Context, stored, value string) error {
	return p.work(ctx, "compare", func() error { return bcrypt.CompareHashAndPassword([]byte(stored), PasswordBytes(value)) })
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
			case err == bcrypt.ErrMismatchedHashAndPassword:
				outcome = "mismatch"
			case err != nil:
				outcome = "error"
			}
			p.observer.Record(ctx, telemetry.Sample{Signal: "credential.password", Operation: op, Outcome: outcome, Duration: time.Since(start)})
		}()
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if p != nil && p.permits != nil {
		select {
		case p.permits <- struct{}{}:
			defer func() { <-p.permits }()
		default:
			return errBusy
		}
	}
	if p != nil && p.observer != nil {
		p.observer.Active(ctx, "credential.password", 1)
		defer p.observer.Active(ctx, "credential.password", -1)
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	// bcrypt cannot interrupt a round. Run on the caller and retain the slot
	// until it finishes; a canceled result must not authorize or persist data.
	err = run()
	if canceled := ctx.Err(); canceled != nil {
		return canceled
	}
	return err
}
