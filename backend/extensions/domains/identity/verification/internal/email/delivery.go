package email

import (
	"context"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
)

func (s *Sender) reserve(ctx context.Context, in store.EmailReservationInput, counts func(store.EmailChallenge, time.Time) (int, int, bool)) (*store.DeliveryReservation, error) {
	if s.Deliveries != nil {
		return s.Deliveries.ReserveDelivery(ctx, in, s.Now, counts)
	}
	restore, err := s.Challenges.ReserveEmail(ctx, in, s.Now, counts)
	if err != nil || restore == nil {
		return nil, err
	}
	return &store.DeliveryReservation{Restore: func(ctx context.Context) (bool, error) {
		return false, restore(ctx) // The legacy callback does not report its match count.
	}}, nil
}

type classifiedMailer interface {
	SendVerificationResult(context.Context, string, string, string) (string, error)
}

func (s *Sender) send(ctx context.Context, to string, mail api.Email) (string, error) {
	if sender, ok := s.Mailer.(classifiedMailer); s.Deliveries != nil && ok {
		state, err := sender.SendVerificationResult(ctx, to, mail.Subject, mail.HTML)
		if err == nil {
			return "accepted", nil
		}
		switch state {
		case "pre_send", "rejected":
			return state, err
		default:
			return "unknown", err
		}
	}
	if err := s.Mailer.SendVerification(ctx, to, mail.Subject, mail.HTML); err != nil {
		return "unknown", err
	}
	return "accepted", nil
}

// SMTP is invoked only after the reservation transaction returns. Every live
// sender error gets the original, full compensation budget before bookkeeping.
func (s *Sender) deliver(ctx context.Context, to string, mail api.Email, receipt *store.DeliveryReservation) (error, error) {
	state, sendErr := s.send(ctx, to, mail)
	finish := context.WithoutCancel(ctx)
	if sendErr == nil {
		if receipt.Finish != nil {
			write, cancel := context.WithTimeout(finish, 5*time.Second)
			defer cancel()
			_ = receipt.Finish(write, state)
		}
		return nil, nil
	}
	undo, cancel := context.WithTimeout(finish, 5*time.Second)
	defer cancel()
	matched, restoreErr := receipt.Restore(undo)
	if receipt.Resolve != nil {
		write, stop := context.WithTimeout(finish, 5*time.Second)
		defer stop()
		_ = receipt.Resolve(write, state, matched, restoreErr)
	}
	return sendErr, restoreErr
}
