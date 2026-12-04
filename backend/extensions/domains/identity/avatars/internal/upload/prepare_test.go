package upload

import (
	"context"
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
)

type fakeSigner struct {
	url, key string
	err      error
}

func (f fakeSigner) AvatarUpload(context.Context, int64) (string, string, error) {
	return f.url, f.key, f.err
}

type denyAdmission struct{}

func (denyAdmission) Begin(context.Context, admission.Class, admission.Subject) (func(), bool) {
	return func() {}, false
}
func (denyAdmission) AllowOrigin(context.Context, admission.Class) bool { return true }

func TestCreateSessionDecisions(t *testing.T) {
	p := access.Principal{AccountID: "0194f000-0000-7000-8000-000000000001", UID: 42}
	r := CreateSession(t.Context(), p, fakeSigner{url: "https://img/u", key: "k1"}, nil)
	if r.Decision != Ready || r.UploadURL != "https://img/u" || r.AssetKey != "k1" {
		t.Fatalf("ready result = %+v", r)
	}
	r = CreateSession(t.Context(), p, fakeSigner{}, denyAdmission{})
	if r.Decision != SigningDenied {
		t.Fatalf("denied result = %+v", r)
	}
	r = CreateSession(t.Context(), p, fakeSigner{err: errors.New("boom")}, nil)
	if r.Decision != SigningFailed || r.Cause == nil {
		t.Fatalf("failed result = %+v", r)
	}
}
