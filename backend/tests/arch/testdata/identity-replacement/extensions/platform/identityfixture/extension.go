// Package identityfixture implements external identity, username and proof providers for one release.
package identityfixture

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"sync/atomic"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
)

type Summary = struct {
	AccountID string
	UID       int64
	Email     string
	Roles     []string
	CreatedAt int64
}

type observed struct {
	constructed atomic.Int32
	checked     atomic.Bool
}

type directoryProvider struct{ observed *observed }
type nameProvider struct{ observed *observed }
type proofProvider struct{ observed *observed }
type Subjects struct{ get func() *directoryProvider }
type Names struct{ get func() *nameProvider }
type Proofs struct{ get func() *proofProvider }

func (s *Subjects) ByUID(_ context.Context, uid int64) (Summary, bool, error) {
	s.get().observed.checked.Store(uid == 7)
	return Summary{}, false, nil
}
func (*Subjects) ByAccountID(context.Context, string) (Summary, bool, error) {
	return Summary{}, false, errors.New("unexpected account lookup")
}
func (*Subjects) BatchByAccountIDs(context.Context, []string) (map[string]Summary, error) {
	return nil, errors.New("unexpected batch lookup")
}
func (*Subjects) BatchByUIDs(context.Context, []int64) (map[int64]Summary, error) {
	return nil, errors.New("unexpected batch lookup")
}

func (n *Names) NameAvailable(_ context.Context, name, exclude string) (bool, error) {
	n.get().observed.checked.Store(name == "sample" && exclude == "")
	return true, nil
}

func (*Proofs) VerifyEmail(context.Context, string, string, string) error {
	return errors.New("private-proof-provider-fixture")
}
func (*Proofs) VerifyAccount(context.Context, string, string, string, string) error {
	return errors.New("unexpected session proof consumption")
}

type opaqueProofFailure struct{}

func (opaqueProofFailure) Error() string { panic("private-proof-provider-fixture") }

func (*Proofs) VerifyLoginTOTP(context.Context, string, string, string) error {
	return opaqueProofFailure{}
}
func (p *Proofs) StateByEmail(_ context.Context, email string) api.FactorState {
	p.get().observed.checked.Store(email == "user@example.test")
	return api.FactorState{Condition: api.FactorDisabled}
}
func (*Proofs) StateBySession(context.Context, string, string) api.FactorState {
	return api.FactorState{Condition: api.FactorSessionUnavailable}
}

type Instances struct {
	subjects *Subjects
	names    *Names
	proofs   *Proofs
	traces   [3]observed
}

func Register() (*Subjects, *Names, *Proofs, *Instances, error) {
	x := &Instances{}
	x.subjects = &Subjects{sync.OnceValue(func() *directoryProvider {
		x.traces[0].constructed.Add(1)
		return &directoryProvider{&x.traces[0]}
	})}
	x.names = &Names{sync.OnceValue(func() *nameProvider {
		x.traces[1].constructed.Add(1)
		return &nameProvider{&x.traces[1]}
	})}
	x.proofs = &Proofs{sync.OnceValue(func() *proofProvider {
		x.traces[2].constructed.Add(1)
		return &proofProvider{&x.traces[2]}
	})}
	return x.subjects, x.names, x.proofs, x, nil
}

type DirectoryConsumer interface {
	ByUID(context.Context, int64) (Summary, bool, error)
}
type NameConsumer interface {
	NameAvailable(context.Context, string, string) (bool, error)
}
type ProofConsumer interface {
	VerifyEmail(context.Context, string, string, string) error
}
type Consumer struct {
	Directory DirectoryConsumer
	Names     NameConsumer
	Proofs    ProofConsumer
	Created   *Instances
}

func RegisterObserver(out transport.Routes, c Consumer) error {
	const id = "GET /identity-replacement/observed"
	return out.AddRoute(transport.Route{ID: id, Method: "GET", Path: "/identity-replacement/observed", OperationOwner: "identity-observer", OperationName: id, Handle: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		x := c.Created
		values := struct {
			Counts  [3]int32
			Checked [3]bool
			Same    [3]bool
		}{
			Counts:  [3]int32{x.traces[0].constructed.Load(), x.traces[1].constructed.Load(), x.traces[2].constructed.Load()},
			Checked: [3]bool{x.traces[0].checked.Load(), x.traces[1].checked.Load(), x.traces[2].checked.Load()},
			Same:    [3]bool{c.Directory == x.subjects, c.Names == x.names, c.Proofs == x.proofs},
		}
		_ = json.NewEncoder(w).Encode(values)
	})})
}
