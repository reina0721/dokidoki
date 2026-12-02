package registration

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/credentials"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/identifier"
	"golang.org/x/crypto/bcrypt"
	"strings"
	"time"
)

type Invitations interface {
	Available(context.Context, string) (bool, error)
	Claim(context.Context, string, int64, string, int64) (bool, error)
}
type Profiles interface {
	NormalizeUsername(string) string
	Seed(context.Context, string, int64, string, *string, int64) error
}
type Proof interface {
	VerifyEmail(context.Context, string, string, string) error
}
type Accounts struct {
	Store       api.CredentialStore
	Invitations Invitations
	Profiles    Profiles
	Proofs      Proof
	Tx          transaction.Transactor
}

func (s *Accounts) Register(ctx context.Context, in api.RegistrationInput) api.RegistrationResult {
	name := s.Profiles.NormalizeUsername(in.Username)
	if !identifier.Email.MatchString(in.Email) || in.PasswordHash == "" || in.VerificationCode == "" || name == "" {
		return api.RegistrationResult{Message: "用户注册失败：提交的用户信息不合法"}
	}
	available, checkErr := s.Invitations.Available(ctx, in.InvitationCode)
	if checkErr != nil || !available {
		return api.RegistrationResult{Message: "用户注册失败：未提供邀请码或邀请码无效"}
	}
	exists, err := s.Store.EmailExists(ctx, in.Email)
	if exists {
		return api.RegistrationResult{Message: "用户注册失败：用户邮箱重复"}
	}
	if err != nil {
		return api.RegistrationResult{Message: "用户注册失败：用户邮箱查重时出现异常"}
	}
	if err = s.Proofs.VerifyEmail(ctx, strings.ToLower(in.Email), in.VerificationCode, "registration"); err != nil {
		return api.RegistrationResult{Message: "用户注册失败：用户邮箱查重时出现异常：" + err.Error()}
	}
	hash, err := bcrypt.GenerateFromPassword(credentials.PasswordBytes(in.PasswordHash), 8)
	if err != nil {
		return api.RegistrationResult{Message: "用户注册失败：无法保存用户资料"}
	}
	now := time.Now().UnixMilli()
	record := api.Credentials{UUID: credentials.UUID(), Email: in.Email, EmailLower: strings.ToLower(in.Email), Password: string(hash), PasswordHint: in.PasswordHint,
		Token: credentials.Token(), Hint: credentials.Token(), Roles: []string{"user"}, Factor: "none", Created: now, Edited: now, PasswordUpdated: now}
	uid, err := s.Persist(ctx, record, name, in.Nickname, in.InvitationCode)
	if errors.Is(err, ErrInvitationUnavailable) {
		return api.RegistrationResult{Message: "用户注册失败：未提供邀请码或邀请码无效"}
	}
	if err != nil {
		return api.RegistrationResult{Message: "用户注册失败：无法保存用户资料"}
	}
	return api.RegistrationResult{Success: true, Message: "用户注册成功", UID: &uid, UUID: record.UUID, Token: record.Token}
}
