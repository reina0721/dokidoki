package store

import (
	"context"
	"encoding/hex"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

type FactorAccount struct {
	UUID       string `store:"UUID"`
	Email      string `store:"email"`
	EmailLower string `store:"emailLowerCase"`
	Type       string `store:"authenticatorType"`
	Password   string `store:"passwordHashHash"`
}

type TOTPDevice struct {
	ID       string   `store:"_id"`
	UUID     string   `store:"UUID"`
	Enabled  bool     `store:"enabled"`
	Secret   string   `store:"secret"`
	OTPAuth  string   `store:"otpAuth"`
	Backups  []string `store:"backupCodeHash"`
	Recovery string   `store:"recoveryCodeHash"`
	Created  int64    `store:"createDateTime"`
}

type EmailChallenge struct {
	ID          string `store:"_id"`
	Code        string `store:"verificationCode"`
	Created     int64  `store:"verificationCreatedDate"`
	LastAttempt *int64 `store:"lastVerifierAttemptDate"`
	Sends       int    `store:"totalCreateTimesToday"`
	Attempts    int    `store:"totalVerifierTimesToday"`
	Used        bool   `store:"used"`
}

// VerifiedTOTP identifies the claimed device and single-use proof the caller checked.
type VerifiedTOTP struct {
	Device     TOTPDevice
	BackupHash string
	Recovery   bool
}

type EmailReservationInput struct {
	Bound                              bool
	Owner, Email, Purpose, Actor, Code string
}

type Accounts interface {
	ValidEmail(string) bool
	FactorSession(context.Context, string, string) (string, string, string, string, string, error)
	FactorByEmail(context.Context, string) (string, string, string, string, string, error)
	EnrollFactor(context.Context, string, string, string, int64) error
	FinishTOTPLogin(context.Context, string, string, bool, int64) error
	DisableFactor(context.Context, string, string, string, string, int64) error
}

type AccountReader struct{ Accounts }

func account(uuid, email, lower, kind, password string, err error) (FactorAccount, error) {
	return FactorAccount{uuid, email, lower, kind, password}, err
}

func (a AccountReader) Session(ctx context.Context, uuid, token string) (FactorAccount, error) {
	return account(a.FactorSession(ctx, uuid, token))
}

func (a AccountReader) AccountByEmail(ctx context.Context, lower string) (FactorAccount, error) {
	return account(a.FactorByEmail(ctx, lower))
}

// ValidID verifies an opaque non-zero 24-hex or canonical lowercase 36-char UUID record ID.
func ValidID(id string) bool {
	if id == "" || strings.ToLower(id) != id {
		return false
	}
	if len(id) == 24 {
		if id == "000000000000000000000000" {
			return false
		}
		_, err := hex.DecodeString(id)
		return err == nil
	}
	if len(id) == 36 && id != "00000000-0000-0000-0000-000000000000" &&
		id[8] == '-' && id[13] == '-' && id[18] == '-' && id[23] == '-' {
		compact := id[:8] + id[9:13] + id[14:18] + id[19:23] + id[24:]
		_, err := hex.DecodeString(compact)
		return err == nil
	}
	return false
}

func Matched(result datastore.UpdateResult, err error) error {
	if err != nil {
		return err
	}
	if result.Matched != 1 {
		return staleFactor{}
	}
	return nil
}

// staleFactor marks a conditional write which no longer matched its proof.
type staleFactor struct{}

func (staleFactor) Error() string { return "factor state changed during update" }
func (staleFactor) Unwrap() error { return datastore.ErrNotFound }
