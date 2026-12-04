package sessionguard

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/api"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/internal/guard"
)

type Sessions struct{ proof access.SessionProof }
type Paths struct{ proof access.PathProof }

func NewSessions() *Sessions                          { return &Sessions{} }
func NewPaths() *Paths                                { return &Paths{} }
func (*Sessions) Identity(access.SessionProof) string { return "session" }
func (*Paths) Identity(access.PathProof) string       { return "path" }

func (s *Sessions) AddSession(p access.SessionProof) error {
	if p == nil || s.proof != nil {
		return errors.New("missing or duplicate session proof")
	}
	s.proof = p
	return nil
}
func (s *Paths) AddPath(p access.PathProof) error {
	if p == nil || s.proof != nil {
		return errors.New("missing or duplicate path proof")
	}
	s.proof = p
	return nil
}

type ProofInputs struct {
	Sessions  *Sessions
	Paths     *Paths
	Audit     audit.Recorder
	Admission admission.Policy
}

func BindProofs(in ProofInputs) (result *api.Auth, err error) {
	if in.Sessions == nil || in.Sessions.proof == nil || in.Paths == nil || in.Paths.proof == nil {
		return nil, errors.New("sessionguard requires both contributed proofs")
	}
	return guard.NewPolicyAuth(decisions{in.Sessions.proof, in.Paths.proof}, in.Audit, in.Admission), nil
}
