package sessionguard

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/api"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/internal/guard"
)

type SessionResolvers struct{ resolve access.SessionResolver }
type DirectSessionResolvers struct{ resolve access.DirectSessionResolver }
type PermissionChecks struct{ check access.PermissionCheck }
type DirectPermissionChecks struct{ check access.DirectPermissionCheck }

func NewSessionResolvers() *SessionResolvers                               { return &SessionResolvers{} }
func NewDirectSessionResolvers() *DirectSessionResolvers                   { return &DirectSessionResolvers{} }
func NewPermissionChecks() *PermissionChecks                               { return &PermissionChecks{} }
func NewDirectPermissionChecks() *DirectPermissionChecks                   { return &DirectPermissionChecks{} }
func (*SessionResolvers) Identity(access.SessionResolver) string           { return "session-resolver" }
func (*DirectSessionResolvers) Identity(access.DirectSessionResolver) string { return "direct-session-resolver" }
func (*PermissionChecks) Identity(access.PermissionCheck) string           { return "permission-check" }
func (*DirectPermissionChecks) Identity(access.DirectPermissionCheck) string { return "direct-permission-check" }

func (s *SessionResolvers) AddResolver(r access.SessionResolver) error {
	if r == nil || s.resolve != nil {
		return errors.New("missing or duplicate session resolver")
	}
	s.resolve = r
	return nil
}

func (s *DirectSessionResolvers) AddDirectResolver(r access.DirectSessionResolver) error {
	if r == nil || s.resolve != nil {
		return errors.New("missing or duplicate direct session resolver")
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

func (s *DirectPermissionChecks) AddDirectPermissionCheck(c access.DirectPermissionCheck) error {
	if c == nil || s.check != nil {
		return errors.New("missing or duplicate direct permission check")
	}
	s.check = c
	return nil
}

type ProofInputs struct {
	SessionResolvers       *SessionResolvers
	DirectSessionResolvers *DirectSessionResolvers
	PermissionChecks       *PermissionChecks
	DirectPermissionChecks *DirectPermissionChecks
	Audit                  audit.Recorder
	Admission              admission.Policy
	Responder              transport.Responder
	Clock                  clock.Source
}

func BindProofs(in ProofInputs) (result *api.Auth, err error) {
	if in.SessionResolvers == nil || in.SessionResolvers.resolve == nil || in.PermissionChecks == nil || in.PermissionChecks.check == nil {
		return nil, errors.New("sessionguard requires session resolver and permission check")
	}
	var directRes access.DirectSessionResolver
	if in.DirectSessionResolvers != nil {
		directRes = in.DirectSessionResolvers.resolve
	}
	var directPerm access.DirectPermissionCheck
	if in.DirectPermissionChecks != nil {
		directPerm = in.DirectPermissionChecks.check
	}
	return guard.NewModernAuthWithOptions(guard.Options{
		Resolver:       in.SessionResolvers.resolve,
		DirectResolver: directRes,
		PermCheck:      in.PermissionChecks.check,
		DirectPerm:     directPerm,
		Recorder:       in.Audit,
		Policy:         in.Admission,
		Responder:      in.Responder,
		Clock:          in.Clock,
	}), nil
}
