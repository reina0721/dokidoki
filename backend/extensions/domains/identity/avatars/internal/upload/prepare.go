package upload

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
)

type Signer interface {
	AvatarUpload(context.Context, int64) (string, string, error)
}

type Decision uint8

const (
	SigningDenied Decision = iota
	SigningFailed
	Ready
)

type Result struct {
	Decision  Decision
	Cause     error
	UploadURL string
	AssetKey  string
}

// CreateSession checks signing admission for the verified principal and creates one direct upload session.
func CreateSession(ctx context.Context, principal access.Principal, images Signer, policy admission.Policy) Result {
	subject := admission.VerifiedUUID(principal.AccountID)
	if principal.AccountID == "" && principal.UID > 0 {
		subject = admission.VerifiedUID(principal.UID)
	}
	release, ok := admission.BeginSigning(ctx, policy, subject)
	if !ok {
		return Result{Decision: SigningDenied}
	}
	defer release()
	url, key, err := images.AvatarUpload(ctx, principal.UID)
	if err != nil {
		return Result{Decision: SigningFailed, Cause: err}
	}
	return Result{Decision: Ready, UploadURL: url, AssetKey: key}
}
