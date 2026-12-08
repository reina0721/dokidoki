// Package fido encapsulates github.com/go-webauthn/webauthn ceremony generation
// and cryptographic verification without leaking webauthn or net/http types outside
// this private package.
package fido

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/passkeys/api"
)

var (
	ErrMisconfigured      = errors.New("webauthn relying party is not configured")
	ErrVerificationFailed = errors.New("webauthn ceremony verification failed")
)

// RPConfig captures effective Relying Party settings for a single FIDO2 ceremony.
type RPConfig struct {
	RPID                  string
	RPDisplayName         string
	RPOrigins             []string
	UserVerification      string
	AttestationPreference string
	ChallengeTTL          time.Duration
}

// UserInfo supplies neutral account identity and existing credentials to FIDO2 ceremonies.
type UserInfo struct {
	AccountID   string
	Name        string
	DisplayName string
	Credentials []api.CredentialRecord
}

// BeginResult holds serialized WebAuthn client options and server-side session data.
type BeginResult struct {
	PublicKeyJSON   []byte
	SessionDataJSON []byte
}

// AssertionResult captures verified credential identity, flags, and clone warning signal.
type AssertionResult struct {
	AccountID    string
	CredentialID string
	SignCount    uint32
	CloneWarning bool
	BackupState  bool
	UserPresent  bool
	UserVerified bool
}

// DiscoverableLookup resolves the account and credentials for a discoverable assertion
// from the base64url credential ID and the authenticator's userHandle (account ID).
type DiscoverableLookup func(credentialID, userHandleAccountID string) (UserInfo, error)

type fidoUser struct {
	id          []byte
	name        string
	displayName string
	credentials []webauthn.Credential
}

func (u fidoUser) WebAuthnID() []byte                         { return u.id }
func (u fidoUser) WebAuthnName() string                       { return u.name }
func (u fidoUser) WebAuthnDisplayName() string                { return u.displayName }
func (u fidoUser) WebAuthnCredentials() []webauthn.Credential { return u.credentials }

func toFidoUser(info UserInfo) fidoUser {
	name := strings.TrimSpace(info.Name)
	if name == "" {
		name = info.AccountID
	}
	displayName := strings.TrimSpace(info.DisplayName)
	if displayName == "" {
		displayName = name
	}
	creds := make([]webauthn.Credential, 0, len(info.Credentials))
	for _, rec := range info.Credentials {
		creds = append(creds, toWebAuthnCredential(rec))
	}
	return fidoUser{
		id:          []byte(info.AccountID),
		name:        name,
		displayName: displayName,
		credentials: creds,
	}
}

func newWebAuthn(cfg RPConfig) (*webauthn.WebAuthn, error) {
	if strings.TrimSpace(cfg.RPID) == "" || len(cfg.RPOrigins) == 0 {
		return nil, ErrMisconfigured
	}
	displayName := strings.TrimSpace(cfg.RPDisplayName)
	if displayName == "" {
		displayName = "DokiDoki"
	}
	ttl := cfg.ChallengeTTL
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	uv := parseUserVerification(cfg.UserVerification)
	att := parseAttestationPreference(cfg.AttestationPreference)

	wa, err := webauthn.New(&webauthn.Config{
		RPID:                  strings.TrimSpace(cfg.RPID),
		RPDisplayName:         displayName,
		RPOrigins:             slices.Clone(cfg.RPOrigins),
		AttestationPreference: att,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementPreferred,
			UserVerification: uv,
		},
		// Expiration is enforced atomically in the datastore against the injected clock.Source.
		Timeouts: webauthn.TimeoutsConfig{
			Login: webauthn.TimeoutConfig{
				Enforce:    false,
				Timeout:    ttl,
				TimeoutUVD: ttl,
			},
			Registration: webauthn.TimeoutConfig{
				Enforce:    false,
				Timeout:    ttl,
				TimeoutUVD: ttl,
			},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrMisconfigured, err)
	}
	return wa, nil
}

// BeginRegistration constructs FIDO2 PublicKeyCredentialCreationOptions excluding existing credentials.
func BeginRegistration(cfg RPConfig, user UserInfo) (BeginResult, error) {
	wa, err := newWebAuthn(cfg)
	if err != nil {
		return BeginResult{}, err
	}
	fu := toFidoUser(user)
	exclusions := make([]protocol.CredentialDescriptor, 0, len(fu.credentials))
	for _, c := range fu.credentials {
		exclusions = append(exclusions, c.Descriptor())
	}
	var opts []webauthn.RegistrationOption
	if len(exclusions) > 0 {
		opts = append(opts, webauthn.WithExclusions(exclusions))
	}
	creation, sessionData, err := wa.BeginRegistration(fu, opts...)
	if err != nil {
		return BeginResult{}, err
	}
	pubJSON, err := json.Marshal(creation.Response)
	if err != nil {
		return BeginResult{}, err
	}
	sessJSON, err := json.Marshal(sessionData)
	if err != nil {
		return BeginResult{}, err
	}
	return BeginResult{
		PublicKeyJSON:   pubJSON,
		SessionDataJSON: sessJSON,
	}, nil
}

// FinishRegistration parses raw attestation response JSON bytes and verifies them against saved sessionData.
func FinishRegistration(cfg RPConfig, user UserInfo, sessionDataJSON string, credentialResponseJSON []byte) (api.CredentialRecord, error) {
	wa, err := newWebAuthn(cfg)
	if err != nil {
		return api.CredentialRecord{}, err
	}
	var sessionData webauthn.SessionData
	if err := json.Unmarshal([]byte(sessionDataJSON), &sessionData); err != nil {
		return api.CredentialRecord{}, fmt.Errorf("%w: invalid session data", ErrVerificationFailed)
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(credentialResponseJSON)
	if err != nil {
		return api.CredentialRecord{}, fmt.Errorf("%w: %v", ErrVerificationFailed, err)
	}
	cred, err := wa.CreateCredential(toFidoUser(user), sessionData, parsed)
	if err != nil {
		return api.CredentialRecord{}, fmt.Errorf("%w: %v", ErrVerificationFailed, err)
	}
	return fromWebAuthnCredential(user.AccountID, cred), nil
}

// BeginLogin constructs non-discoverable PublicKeyCredentialRequestOptions scoped to user's credentials.
func BeginLogin(cfg RPConfig, user UserInfo) (BeginResult, error) {
	wa, err := newWebAuthn(cfg)
	if err != nil {
		return BeginResult{}, err
	}
	assertion, sessionData, err := wa.BeginLogin(toFidoUser(user))
	if err != nil {
		return BeginResult{}, err
	}
	pubJSON, err := json.Marshal(assertion.Response)
	if err != nil {
		return BeginResult{}, err
	}
	sessJSON, err := json.Marshal(sessionData)
	if err != nil {
		return BeginResult{}, err
	}
	return BeginResult{
		PublicKeyJSON:   pubJSON,
		SessionDataJSON: sessJSON,
	}, nil
}

// BeginDiscoverableLogin constructs usernameless/discoverable PublicKeyCredentialRequestOptions.
func BeginDiscoverableLogin(cfg RPConfig) (BeginResult, error) {
	wa, err := newWebAuthn(cfg)
	if err != nil {
		return BeginResult{}, err
	}
	assertion, sessionData, err := wa.BeginDiscoverableLogin()
	if err != nil {
		return BeginResult{}, err
	}
	pubJSON, err := json.Marshal(assertion.Response)
	if err != nil {
		return BeginResult{}, err
	}
	sessJSON, err := json.Marshal(sessionData)
	if err != nil {
		return BeginResult{}, err
	}
	return BeginResult{
		PublicKeyJSON:   pubJSON,
		SessionDataJSON: sessJSON,
	}, nil
}

// FinishLogin verifies a non-discoverable assertion response for a known user.
func FinishLogin(cfg RPConfig, user UserInfo, sessionDataJSON string, assertionResponseJSON []byte) (AssertionResult, error) {
	wa, err := newWebAuthn(cfg)
	if err != nil {
		return AssertionResult{}, err
	}
	var sessionData webauthn.SessionData
	if err := json.Unmarshal([]byte(sessionDataJSON), &sessionData); err != nil {
		return AssertionResult{}, fmt.Errorf("%w: invalid session data", ErrVerificationFailed)
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(assertionResponseJSON)
	if err != nil {
		return AssertionResult{}, fmt.Errorf("%w: %v", ErrVerificationFailed, err)
	}
	cred, err := wa.ValidateLogin(toFidoUser(user), sessionData, parsed)
	if err != nil {
		return AssertionResult{}, fmt.Errorf("%w: %v", ErrVerificationFailed, err)
	}
	return toAssertionResult(user.AccountID, cred), nil
}

// FinishDiscoverableLogin verifies a discoverable (usernameless) passkey assertion response.
func FinishDiscoverableLogin(cfg RPConfig, lookup DiscoverableLookup, sessionDataJSON string, assertionResponseJSON []byte) (AssertionResult, error) {
	wa, err := newWebAuthn(cfg)
	if err != nil {
		return AssertionResult{}, err
	}
	if lookup == nil {
		return AssertionResult{}, ErrVerificationFailed
	}
	var sessionData webauthn.SessionData
	if err := json.Unmarshal([]byte(sessionDataJSON), &sessionData); err != nil {
		return AssertionResult{}, fmt.Errorf("%w: invalid session data", ErrVerificationFailed)
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(assertionResponseJSON)
	if err != nil {
		return AssertionResult{}, fmt.Errorf("%w: %v", ErrVerificationFailed, err)
	}
	var matchedAccountID string
	handler := func(rawID, userHandle []byte) (webauthn.User, error) {
		credID := EncodeCredentialID(rawID)
		handleAccountID := string(userHandle)
		info, err := lookup(credID, handleAccountID)
		if err != nil {
			return nil, err
		}
		if info.AccountID == "" || (len(userHandle) > 0 && !bytes.Equal([]byte(info.AccountID), userHandle)) {
			return nil, errors.New("credential owner mismatch")
		}
		matchedAccountID = info.AccountID
		return toFidoUser(info), nil
	}
	u, cred, err := wa.ValidatePasskeyLogin(handler, sessionData, parsed)
	if err != nil {
		return AssertionResult{}, fmt.Errorf("%w: %v", ErrVerificationFailed, err)
	}
	if matchedAccountID == "" && u != nil {
		matchedAccountID = string(u.WebAuthnID())
	}
	return toAssertionResult(matchedAccountID, cred), nil
}

// EncodeCredentialID converts raw WebAuthn credential ID bytes into canonical unpadded base64url.
func EncodeCredentialID(rawID []byte) string {
	return base64.RawURLEncoding.EncodeToString(rawID)
}

func toAssertionResult(accountID string, cred *webauthn.Credential) AssertionResult {
	return AssertionResult{
		AccountID:    accountID,
		CredentialID: EncodeCredentialID(cred.ID),
		SignCount:    cred.Authenticator.SignCount,
		CloneWarning: cred.Authenticator.CloneWarning,
		BackupState:  cred.Flags.BackupState,
		UserPresent:  cred.Flags.UserPresent,
		UserVerified: cred.Flags.UserVerified,
	}
}

func fromWebAuthnCredential(accountID string, cred *webauthn.Credential) api.CredentialRecord {
	transports := make([]string, 0, len(cred.Transport))
	for _, t := range cred.Transport {
		s := strings.TrimSpace(string(t))
		if s != "" && !slices.Contains(transports, s) {
			transports = append(transports, s)
		}
	}
	return api.CredentialRecord{
		CredentialID:      EncodeCredentialID(cred.ID),
		AccountID:         accountID,
		RawID:             slices.Clone(cred.ID),
		PublicKey:         slices.Clone(cred.PublicKey),
		AttestationType:   cred.AttestationType,
		AttestationFormat: cred.AttestationType,
		Transports:        transports,
		AAGUID:            formatAAGUID(cred.Authenticator.AAGUID),
		SignCount:         cred.Authenticator.SignCount,
		CloneWarning:      cred.Authenticator.CloneWarning,
		BackupEligible:    cred.Flags.BackupEligible,
		BackupState:       cred.Flags.BackupState,
		UserPresent:       cred.Flags.UserPresent,
		UserVerified:      cred.Flags.UserVerified,
	}
}

func toWebAuthnCredential(rec api.CredentialRecord) webauthn.Credential {
	transports := make([]protocol.AuthenticatorTransport, 0, len(rec.Transports))
	for _, t := range rec.Transports {
		if trimmed := strings.TrimSpace(t); trimmed != "" {
			transports = append(transports, protocol.AuthenticatorTransport(trimmed))
		}
	}
	attType := rec.AttestationType
	if attType == "" {
		attType = rec.AttestationFormat
	}
	return webauthn.Credential{
		ID:              slices.Clone(rec.RawID),
		PublicKey:       slices.Clone(rec.PublicKey),
		AttestationType: attType,
		Transport:       transports,
		Flags: webauthn.CredentialFlags{
			UserPresent:    rec.UserPresent,
			UserVerified:   rec.UserVerified,
			BackupEligible: rec.BackupEligible,
			BackupState:    rec.BackupState,
		},
		Authenticator: webauthn.Authenticator{
			AAGUID:       parseAAGUID(rec.AAGUID),
			SignCount:    rec.SignCount,
			CloneWarning: rec.CloneWarning,
		},
	}
}

func formatAAGUID(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	if len(raw) == 16 {
		return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:16])
	}
	return hex.EncodeToString(raw)
}

func parseAAGUID(s string) []byte {
	cleaned := strings.ReplaceAll(strings.TrimSpace(s), "-", "")
	if cleaned == "" {
		return nil
	}
	b, err := hex.DecodeString(cleaned)
	if err != nil {
		return nil
	}
	return b
}

func parseUserVerification(raw string) protocol.UserVerificationRequirement {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "required":
		return protocol.VerificationRequired
	case "discouraged":
		return protocol.VerificationDiscouraged
	default:
		return protocol.VerificationPreferred
	}
}

func parseAttestationPreference(raw string) protocol.ConveyancePreference {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "indirect":
		return protocol.PreferIndirectAttestation
	case "direct":
		return protocol.PreferDirectAttestation
	default:
		return protocol.PreferNoAttestation
	}
}
