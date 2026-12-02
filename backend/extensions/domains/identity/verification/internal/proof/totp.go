package proof

import (
	"context"
	"encoding/base32"
	"errors"
	"strings"
	"time"

	"github.com/pquerna/otp/hotp"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
	"golang.org/x/crypto/bcrypt"
)

func (s *Service) CheckTOTP(ctx context.Context, uuid, pendingURI, code string, allowBackup, allowRecovery bool) (store.VerifiedTOTP, error) {
	var proof store.VerifiedTOTP
	if err := ctx.Err(); err != nil {
		return proof, FromStore(err)
	}
	if uuid == "" || code == "" {
		return proof, invalidFactor
	}
	now := s.Now()
	device, err := s.Store.ClaimTOTP(ctx, uuid, pendingURI, now, s.Limits.TOTPAttempts, s.Limits.TOTPLock)
	if err != nil {
		return proof, FromStore(err)
	}
	if err := ctx.Err(); err != nil {
		return proof, FromStore(err)
	}
	proof.Device = device
	if len(code) > 6 {
		if !allowRecovery {
			return proof, invalidFactor
		}
		if err := bcrypt.CompareHashAndPassword([]byte(device.Recovery), []byte(code)); err != nil {
			if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
				return proof, invalidFactor
			}
			return proof, FromStore(err)
		}
		proof.Recovery = true
		return proof, nil
	}
	ok, checkErr := checkTOTP(ctx, device.Secret, code, now, s.Limits.TOTPWindow)
	if ok {
		return proof, nil
	}
	if allowBackup {
		for _, hash := range device.Backups {
			if err := ctx.Err(); err != nil {
				return proof, FromStore(err)
			}
			if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(code)); err == nil {
				proof.BackupHash = hash
				return proof, nil
			} else if !errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
				checkErr = err
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return proof, FromStore(err)
	}
	if checkErr != nil {
		return proof, FromStore(checkErr)
	}
	return proof, invalidFactor
}

// RFC 6238, six decimal digits, HMAC-SHA1 and 30-second periods.
func checkTOTP(ctx context.Context, secret, code string, now time.Time, window int) (bool, error) {
	if len(code) != 6 || window < 0 {
		return false, nil
	}
	encoding := base32.StdEncoding.WithPadding(base32.NoPadding)
	key, err := encoding.DecodeString(strings.TrimRight(strings.ToUpper(secret), "="))
	if err != nil || len(key) == 0 {
		return false, errors.New("invalid stored TOTP secret")
	}
	secret = encoding.EncodeToString(key)
	step := now.Unix() / 30
	for offset := -window; ; offset++ {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if hotp.Validate(code, uint64(step+int64(offset)), secret) {
			return true, nil
		}
		if offset == window {
			return false, nil
		}
	}
}
