package upload

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
)

type Subject = struct {
	UUID string
	UID  *int64
}
type Identity interface {
	ValidSession(context.Context, Subject, string) (bool, error)
}
type Signer interface {
	AvatarUpload(context.Context, int64) (string, string, error)
}

type Decision uint8

const (
	InvalidCredentials Decision = iota
	SessionDenied
	SessionFailed
	SigningDenied
	SigningFailed
	Ready
)

type Result struct {
	Decision      Decision
	Cause         error
	URL, Filename string
}

// Prepare delivers the decision while the verified subject owns its signing slot.
func Prepare(ctx context.Context, identity Identity, images Signer, policy admission.Policy, uid *int64, token string, consume func(Result)) {
	if uid == nil || token == "" {
		consume(Result{Decision: InvalidCredentials})
		return
	}
	valid, err := identity.ValidSession(ctx, Subject{UID: uid}, token)
	if err != nil {
		consume(Result{Decision: SessionFailed, Cause: err})
		return
	}
	if !valid {
		consume(Result{Decision: SessionDenied})
		return
	}
	release, ok := admission.BeginSigning(ctx, policy, admission.VerifiedUID(*uid))
	if !ok {
		consume(Result{Decision: SigningDenied})
		return
	}
	defer release()
	url, name, err := images.AvatarUpload(ctx, *uid)
	if err != nil {
		consume(Result{Decision: SigningFailed, Cause: err})
		return
	}
	consume(Result{Decision: Ready, URL: url, Filename: name})
}
