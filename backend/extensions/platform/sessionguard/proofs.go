package sessionguard

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/api"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/internal/guard"
)

type SessionResolvers struct{ resolve access.SessionResolver }
type PermissionChecks struct{ check access.PermissionCheck }

func NewSessionResolvers() *SessionResolvers                   { return &SessionResolvers{} }
func NewPermissionChecks() *PermissionChecks                   { return &PermissionChecks{} }
func (*SessionResolvers) Identity(access.SessionResolver) string { return "session-resolver" }
func (*PermissionChecks) Identity(access.PermissionCheck) string { return "permission-check" }

func (s *SessionResolvers) AddResolver(r access.SessionResolver) error {
	if r == nil || s.resolve != nil {
		return errors.New("missing or duplicate session resolver")
	}
	s.resolve = r
	return nil
}

func (s *PermissionChecks) AddPermissionCheck(c access.PermissionCheck) error {
	if c == nil || s.check != nil {
		return errors.New("missing or duplicate permission check")
	}
	s.check = c
	return nil
}

type ProofInputs struct {
	SessionResolvers *SessionResolvers
	PermissionChecks *PermissionChecks
	Audit            audit.Recorder
	Admission        admission.Policy
	Responder        transport.Responder
}

func BindProofs(in ProofInputs) (result *api.Auth, err error) {
	if in.SessionResolvers == nil || in.SessionResolvers.resolve == nil || in.PermissionChecks == nil || in.PermissionChecks.check == nil {
		return nil, errors.New("sessionguard requires session resolver and permission check")
	}
	return guard.NewModernAuth(in.SessionResolvers.resolve, in.PermissionChecks.check, in.Audit, in.Admission, in.Responder), nil
}
