package proof

import (
	"context"
	"encoding/base32"
	"strings"
	"time"

	"github.com/pquerna/otp/hotp"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
	"golang.org/x/crypto/bcrypt"
)

func (s *Service) CheckTOTP(ctx context.Context, uuid, pendingURI, code string, allowBackup, allowRecovery bool) (store.VerifiedTOTP, error) {
	var proof store.VerifiedTOTP
	if uuid == "" || code == "" {
		return proof, invalidFactor
	}
	now := s.Now()
	device, err := s.Store.ClaimTOTP(ctx, uuid, pendingURI, now, s.Limits.TOTPAttempts, s.Limits.TOTPLock)
	if err != nil {
		return proof, invalidFactor
	}
	proof.Device = device
	if len(code) > 6 {
		if !allowRecovery || bcrypt.CompareHashAndPassword([]byte(device.Recovery), []byte(code)) != nil {
			return proof, invalidFactor
		}
		proof.Recovery = true
		return proof, nil
	}
	if validTOTP(device.Secret, code, now, s.Limits.TOTPWindow) {
		return proof, nil
	}
	if allowBackup {
		for _, hash := range device.Backups {
			if bcrypt.CompareHashAndPassword([]byte(hash), []byte(code)) == nil {
				proof.BackupHash = hash
				return proof, nil
			}
		}
	}
	return proof, invalidFactor
}

// RFC 6238, six decimal digits, HMAC-SHA1 and 30-second periods.
func validTOTP(secret, code string, now time.Time, window int) bool {
	if len(code) != 6 || window < 0 {
		return false
	}
	encoding := base32.StdEncoding.WithPadding(base32.NoPadding)
	key, err := encoding.DecodeString(strings.TrimRight(strings.ToUpper(secret), "="))
	if err != nil || len(key) == 0 {
		return false
	}
	secret = encoding.EncodeToString(key)
	step := now.Unix() / 30
	for offset := -window; ; offset++ {
		if hotp.Validate(code, uint64(step+int64(offset)), secret) {
			return true
		}
		if offset == window {
			return false
		}
	}
}
