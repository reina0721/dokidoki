package proof

import (
	"context"
	"errors"
	"time"

	settings "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
)

// FactorRepository performs the conditional writes that pair proof consumption
// with the account revision observed by the use case. Its methods own the Mongo
// session whenever multiple documents must change together.
type FactorRepository interface {
	Session(context.Context, string, string) (store.FactorAccount, error)
	ClaimTOTP(context.Context, string, string, time.Time, int, time.Duration) (store.TOTPDevice, error)
	ClaimEmail(context.Context, bool, string, string, time.Time, int, time.Duration) (store.EmailChallenge, error)
	ConsumeEmail(context.Context, bool, store.EmailChallenge) error
	ResetTOTP(context.Context, store.VerifiedTOTP, int64) error
	CompleteTOTPLogin(context.Context, string, string, store.VerifiedTOTP, func() time.Time) error
}

type Service struct {
	Store  FactorRepository
	Limits settings.Verification
	Now    func() time.Time
}

func New(store FactorRepository, limits settings.Verification) *Service {
	return &Service{Store: store, Limits: limits.WithDefaults(), Now: time.Now}
}

var invalidFactor = errors.New("验证码错误、已过期或已达到尝试上限")

func proofResult(err error) error {
	if err != nil {
		return invalidFactor
	}
	return nil
}
func (s *Service) VerifyAccount(ctx context.Context, uuid, token, proof, purpose string) error {
	a, err := s.Store.Session(ctx, uuid, token)
	if err != nil {
		return invalidFactor
	}
	switch a.Type {
	case "totp":
		p, err := s.CheckTOTP(ctx, uuid, "", proof, false, false)
		if err != nil {
			return err
		}
		return proofResult(s.Store.ResetTOTP(ctx, p, s.Now().UnixMilli()))
	case "email":
		return s.emailProof(ctx, true, uuid, proof, purpose)
	case "none", "":
		return s.emailProof(ctx, true, uuid, proof, "update-email")
	default:
		return invalidFactor
	}
}

func (s *Service) VerifyLoginTOTP(ctx context.Context, uuid, token, proof string) error {
	if token == "" {
		return invalidFactor
	}
	p, err := s.CheckTOTP(ctx, uuid, "", proof, true, true)
	if err != nil {
		return err
	}
	return proofResult(s.Store.CompleteTOTPLogin(ctx, uuid, token, p, s.Now))
}
