package rbacfixture

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/secrets"
)

type Reader struct{ file string }
type Policy struct {
	Accounts []struct {
		UUID  string
		UID   int64
		Roles []string
	}
	Roles []struct {
		Name  string
		Paths []string
	}
}

func Load(ctx context.Context, s config.Section) (string, error) {
	n, ok := s.Lookup("EFFECTIVE_PERMISSIONS_FILE")
	if !ok || n == "" {
		return "", errors.New("permissions file missing")
	}
	return n, ctx.Err()
}
func Open(file string) (paths Reader, err error) { return Reader{file}, nil }
func (r Reader) LookupPermissionDirect(ctx context.Context, subject access.Principal, path string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	b, err := os.ReadFile(r.file)
	if err != nil {
		return false, err
	}
	var rules Policy
	if err = json.Unmarshal(b, &rules); err != nil {
		return false, err
	}
	for _, a := range rules.Accounts {
		if subject.AccountID == "" || a.UUID != subject.AccountID {
			continue
		}
		for _, r := range rules.Roles {
			if slices.Contains(a.Roles, r.Name) && slices.Contains(r.Paths, path) {
				return true, nil
			}
		}
	}
	return false, nil
}

type Secret struct{}

func (Secret) Configured() bool { return true }
func (Secret) ReadResource(ctx context.Context, r secrets.Resource) (secrets.Text, error) {
	if r != "console.staging-backend" {
		return secrets.Text{}, errors.New("unexpected purpose")
	}
	return secrets.Text{State: secrets.Present, Value: `{"fixture":"granted"}`}, ctx.Err()
}

func (r Reader) LookupPermission(ctx context.Context, p access.Principal, perm string) (bool, error) {
	return r.LookupPermissionDirect(ctx, p, perm)
}
func (Reader) InvalidateAccount(string) {}
func (Reader) InvalidateAll()           {}

type Recorder struct{}

func (Recorder) Record(ctx context.Context, e audit.Event) error { return ctx.Err() }

type AccessInputs struct {
	Sessions interface {
		AddResolver(access.SessionResolver) error
	}
}

type Outputs struct {
	Reader   Secret
	Recorder Recorder
}

func Access(in AccessInputs) (out Outputs, err error) {
	return Outputs{}, in.Sessions.AddResolver(func(ctx context.Context, token string) (access.Principal, bool, error) {
		switch token {
		case "reader", "partial", "absent":
			return access.Principal{AccountID: token, UID: 17}, true, ctx.Err()
		default:
			return access.Principal{}, false, ctx.Err()
		}
	})
}
