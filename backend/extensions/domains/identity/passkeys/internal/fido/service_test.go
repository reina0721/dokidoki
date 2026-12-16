package fido_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/passkeys/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/passkeys/internal/fido"
)

type syntheticAuthenticator struct {
	key        *ecdsa.PrivateKey
	credID     []byte
	aaguid     [16]byte
	signCount  uint32
	userHandle []byte
	rpID       string
	origin     string
}

func newSyntheticAuthenticator(t *testing.T, rpID, origin, accountID string) *syntheticAuthenticator {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate P-256 key: %v", err)
	}
	credID := make([]byte, 32)
	if _, err := rand.Read(credID); err != nil {
		t.Fatalf("random credID: %v", err)
	}
	var aaguid [16]byte
	copy(aaguid[:], []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10})
	return &syntheticAuthenticator{
		key:        key,
		credID:     credID,
		aaguid:     aaguid,
		signCount:  1,
		userHandle: []byte(accountID),
		rpID:       rpID,
		origin:     origin,
	}
}

func encodeCOSEEC2P256(pub *ecdsa.PublicKey) []byte {
	xBytes := make([]byte, 32)
	yBytes := make([]byte, 32)
	pub.X.FillBytes(xBytes)
	pub.Y.FillBytes(yBytes)
	out := make([]byte, 0, 77)
	out = append(out,
		0xa5,       // map(5)
		0x01, 0x02, // 1 (kty): 2 (EC2)
		0x03, 0x26, // 3 (alg): -7 (ES256)
		0x20, 0x01, // -1 (crv): 1 (P-256)
		0x21, 0x58, 0x20, // -2 (x): bstr(32)
	)
	out = append(out, xBytes...)
	out = append(out, 0x22, 0x58, 0x20) // -3 (y): bstr(32)
	out = append(out, yBytes...)
	return out
}

func encodeCBORBytes(b []byte) []byte {
	switch {
	case len(b) < 24:
		return append([]byte{0x40 | byte(len(b))}, b...)
	case len(b) < 256:
		return append([]byte{0x58, byte(len(b))}, b...)
	default:
		hdr := []byte{0x59, byte(len(b) >> 8), byte(len(b))}
		return append(hdr, b...)
	}
}

func encodeNoneAttestationObject(authData []byte) []byte {
	out := []byte{0xa3} // map(3)
	out = append(out, 0x63, 'f', 'm', 't', 0x64, 'n', 'o', 'n', 'e')
	out = append(out, 0x67, 'a', 't', 't', 'S', 't', 'm', 't', 0xa0)
	out = append(out, 0x68, 'a', 'u', 't', 'h', 'D', 'a', 't', 'a')
	out = append(out, encodeCBORBytes(authData)...)
	return out
}

func (a *syntheticAuthenticator) createRegistrationResponse(t *testing.T, publicKeyJSON []byte, originOverride string) []byte {
	t.Helper()
	var opts struct {
		Challenge string `json:"challenge"`
	}
	if err := json.Unmarshal(publicKeyJSON, &opts); err != nil {
		t.Fatalf("unmarshal registration options: %v", err)
	}
	origin := a.origin
	if originOverride != "" {
		origin = originOverride
	}
	clientData, err := json.Marshal(map[string]any{
		"type":        "webauthn.create",
		"challenge":   opts.Challenge,
		"origin":      origin,
		"crossOrigin": false,
	})
	if err != nil {
		t.Fatalf("marshal clientData: %v", err)
	}

	rpHash := sha256.Sum256([]byte(a.rpID))
	coseKey := encodeCOSEEC2P256(&a.key.PublicKey)
	authData := make([]byte, 0, 37+16+2+len(a.credID)+len(coseKey))
	authData = append(authData, rpHash[:]...)
	authData = append(authData, 0x5d) // UP | UV | BE | BS | AT
	var cnt [4]byte
	binary.BigEndian.PutUint32(cnt[:], a.signCount)
	authData = append(authData, cnt[:]...)
	authData = append(authData, a.aaguid[:]...)
	var idLen [2]byte
	binary.BigEndian.PutUint16(idLen[:], uint16(len(a.credID)))
	authData = append(authData, idLen[:]...)
	authData = append(authData, a.credID...)
	authData = append(authData, coseKey...)

	attObj := encodeNoneAttestationObject(authData)
	b64 := base64.RawURLEncoding.EncodeToString
	payload, err := json.Marshal(map[string]any{
		"id":    b64(a.credID),
		"rawId": b64(a.credID),
		"type":  "public-key",
		"response": map[string]any{
			"clientDataJSON":    b64(clientData),
			"attestationObject": b64(attObj),
			"transports":        []string{"internal", "hybrid"},
		},
	})
	if err != nil {
		t.Fatalf("marshal registration response: %v", err)
	}
	return payload
}

func (a *syntheticAuthenticator) createAssertionResponse(t *testing.T, publicKeyJSON []byte, nextSignCount uint32, includeUserHandle bool, originOverride string) []byte {
	t.Helper()
	var opts struct {
		Challenge string `json:"challenge"`
	}
	if err := json.Unmarshal(publicKeyJSON, &opts); err != nil {
		t.Fatalf("unmarshal assertion options: %v", err)
	}
	origin := a.origin
	if originOverride != "" {
		origin = originOverride
	}
	clientData, err := json.Marshal(map[string]any{
		"type":        "webauthn.get",
		"challenge":   opts.Challenge,
		"origin":      origin,
		"crossOrigin": false,
	})
	if err != nil {
		t.Fatalf("marshal clientData: %v", err)
	}

	a.signCount = nextSignCount
	rpHash := sha256.Sum256([]byte(a.rpID))
	authData := make([]byte, 0, 37)
	authData = append(authData, rpHash[:]...)
	authData = append(authData, 0x1d) // UP | UV | BE | BS
	var cnt [4]byte
	binary.BigEndian.PutUint32(cnt[:], a.signCount)
	authData = append(authData, cnt[:]...)

	clientHash := sha256.Sum256(clientData)
	signed := make([]byte, 0, len(authData)+len(clientHash))
	signed = append(signed, authData...)
	signed = append(signed, clientHash[:]...)
	digest := sha256.Sum256(signed)
	sig, err := ecdsa.SignASN1(rand.Reader, a.key, digest[:])
	if err != nil {
		t.Fatalf("sign assertion: %v", err)
	}

	b64 := base64.RawURLEncoding.EncodeToString
	respObj := map[string]any{
		"clientDataJSON":    b64(clientData),
		"authenticatorData": b64(authData),
		"signature":         b64(sig),
	}
	if includeUserHandle {
		respObj["userHandle"] = b64(a.userHandle)
	}
	payload, err := json.Marshal(map[string]any{
		"id":       b64(a.credID),
		"rawId":    b64(a.credID),
		"type":     "public-key",
		"response": respObj,
	})
	if err != nil {
		t.Fatalf("marshal assertion response: %v", err)
	}
	return payload
}

func TestFidoRegistrationLoginDiscoverableAndCloneDetection(t *testing.T) {
	cfg := fido.RPConfig{
		RPID:                  "dokidoki.example",
		RPDisplayName:         "DokiDoki",
		RPOrigins:             []string{"https://dokidoki.example"},
		UserVerification:      "preferred",
		AttestationPreference: "none",
		ChallengeTTL:          5 * time.Minute,
	}
	auth := newSyntheticAuthenticator(t, cfg.RPID, cfg.RPOrigins[0], "acct-42")
	user := fido.UserInfo{AccountID: "acct-42", Name: "alice@dokidoki.example", DisplayName: "alice@dokidoki.example"}

	// 1. Registration begin + finish
	regBegin, err := fido.BeginRegistration(cfg, user)
	if err != nil {
		t.Fatalf("BeginRegistration: %v", err)
	}
	regResp := auth.createRegistrationResponse(t, regBegin.PublicKeyJSON, "")
	cred, err := fido.FinishRegistration(cfg, user, string(regBegin.SessionDataJSON), regResp)
	if err != nil {
		t.Fatalf("FinishRegistration: %v", err)
	}
	if cred.CredentialID != fido.EncodeCredentialID(auth.credID) || cred.AccountID != "acct-42" {
		t.Fatalf("unexpected credential identity: %+v", cred)
	}
	if cred.AAGUID != "01020304-0506-0708-090a-0b0c0d0e0f10" || !cred.BackupEligible || !cred.BackupState || !cred.UserVerified || cred.SignCount != 1 {
		t.Fatalf("unexpected credential metadata: %+v", cred)
	}

	// Wrong origin must be rejected.
	badOriginResp := auth.createRegistrationResponse(t, regBegin.PublicKeyJSON, "https://evil.example")
	if _, err := fido.FinishRegistration(cfg, user, string(regBegin.SessionDataJSON), badOriginResp); !errors.Is(err, fido.ErrVerificationFailed) {
		t.Fatalf("expected ErrVerificationFailed for wrong origin, got %v", err)
	}

	// 2. Non-discoverable login with advancing signCount (1 -> 2)
	user.Credentials = []api.CredentialRecord{cred}
	loginBegin, err := fido.BeginLogin(cfg, user)
	if err != nil {
		t.Fatalf("BeginLogin: %v", err)
	}
	assertionResp := auth.createAssertionResponse(t, loginBegin.PublicKeyJSON, 2, false, "")
	res, err := fido.FinishLogin(cfg, user, string(loginBegin.SessionDataJSON), assertionResp)
	if err != nil {
		t.Fatalf("FinishLogin: %v", err)
	}
	if res.AccountID != "acct-42" || res.SignCount != 2 || res.CloneWarning {
		t.Fatalf("unexpected non-discoverable assertion result: %+v", res)
	}
	cred.SignCount = res.SignCount

	// 3. Discoverable / usernameless login with advancing signCount (2 -> 3)
	discBegin, err := fido.BeginDiscoverableLogin(cfg)
	if err != nil {
		t.Fatalf("BeginDiscoverableLogin: %v", err)
	}
	discResp := auth.createAssertionResponse(t, discBegin.PublicKeyJSON, 3, true, "")
	discRes, err := fido.FinishDiscoverableLogin(cfg, func(credentialID, userHandleAccountID string) (fido.UserInfo, error) {
		if credentialID != cred.CredentialID || userHandleAccountID != "acct-42" {
			return fido.UserInfo{}, errors.New("unexpected lookup")
		}
		return fido.UserInfo{AccountID: "acct-42", Credentials: []api.CredentialRecord{cred}}, nil
	}, string(discBegin.SessionDataJSON), discResp)
	if err != nil {
		t.Fatalf("FinishDiscoverableLogin: %v", err)
	}
	if discRes.AccountID != "acct-42" || discRes.SignCount != 3 || discRes.CloneWarning {
		t.Fatalf("unexpected discoverable result: %+v", discRes)
	}
	cred.SignCount = discRes.SignCount

	// 4. Clone warning when signCount regresses / stalls (stored 3, authenticator sends 3)
	cloneBegin, err := fido.BeginDiscoverableLogin(cfg)
	if err != nil {
		t.Fatalf("BeginDiscoverableLogin(clone): %v", err)
	}
	cloneResp := auth.createAssertionResponse(t, cloneBegin.PublicKeyJSON, 3, true, "")
	cloneRes, err := fido.FinishDiscoverableLogin(cfg, func(credentialID, userHandleAccountID string) (fido.UserInfo, error) {
		return fido.UserInfo{AccountID: "acct-42", Credentials: []api.CredentialRecord{cred}}, nil
	}, string(cloneBegin.SessionDataJSON), cloneResp)
	if err != nil {
		t.Fatalf("FinishDiscoverableLogin(clone): %v", err)
	}
	if !cloneRes.CloneWarning {
		t.Fatalf("expected CloneWarning=true when signCount stalled at 3, got %+v", cloneRes)
	}

	// 5. Misconfigured RP fails cleanly
	if _, err := fido.BeginDiscoverableLogin(fido.RPConfig{}); !errors.Is(err, fido.ErrMisconfigured) {
		t.Fatalf("expected ErrMisconfigured, got %v", err)
	}

	// 6. Android Credential Manager apk-key-hash origin ceremony verifies exact case and rejects lowercased hash.
	apkDigest := sha256.Sum256([]byte("dokidoki-release-signing-cert"))
	androidOrigin := "android:apk-key-hash:" + base64.RawURLEncoding.EncodeToString(apkDigest[:])
	androidCfg := cfg
	androidCfg.RPOrigins = []string{"https://dokidoki.example", androidOrigin}
	androidAuth := newSyntheticAuthenticator(t, androidCfg.RPID, androidOrigin, "acct-android")
	androidUser := fido.UserInfo{AccountID: "acct-android", Name: "android@dokidoki.example", DisplayName: "android@dokidoki.example"}

	andRegBegin, err := fido.BeginRegistration(androidCfg, androidUser)
	if err != nil {
		t.Fatalf("BeginRegistration(android): %v", err)
	}
	andRegResp := androidAuth.createRegistrationResponse(t, andRegBegin.PublicKeyJSON, "")
	andCred, err := fido.FinishRegistration(androidCfg, androidUser, string(andRegBegin.SessionDataJSON), andRegResp)
	if err != nil {
		t.Fatalf("FinishRegistration(android): %v", err)
	}

	// Lowercased hash origin must fail verification.
	loweredOrigin := "android:apk-key-hash:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	badCaseResp := androidAuth.createRegistrationResponse(t, andRegBegin.PublicKeyJSON, loweredOrigin)
	if _, err := fido.FinishRegistration(androidCfg, androidUser, string(andRegBegin.SessionDataJSON), badCaseResp); !errors.Is(err, fido.ErrVerificationFailed) {
		t.Fatalf("expected ErrVerificationFailed for mismatched android apk-key-hash, got %v", err)
	}

	// Discoverable login from Android native passkey succeeds.
	andLoginBegin, err := fido.BeginDiscoverableLogin(androidCfg)
	if err != nil {
		t.Fatalf("BeginDiscoverableLogin(android): %v", err)
	}
	andAssert := androidAuth.createAssertionResponse(t, andLoginBegin.PublicKeyJSON, 2, true, "")
	andRes, err := fido.FinishDiscoverableLogin(androidCfg, func(credentialID, userHandleAccountID string) (fido.UserInfo, error) {
		return fido.UserInfo{AccountID: "acct-android", Credentials: []api.CredentialRecord{andCred}}, nil
	}, string(andLoginBegin.SessionDataJSON), andAssert)
	if err != nil || andRes.AccountID != "acct-android" {
		t.Fatalf("FinishDiscoverableLogin(android) = (%+v, %v)", andRes, err)
	}
}
