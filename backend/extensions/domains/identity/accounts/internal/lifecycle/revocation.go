package lifecycle

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
)

// CredentialRevocationHooks collects passive accounts.credential-revocation@1
// contributions before sealing so account security events revoke auxiliary
// credentials without cross-leaf imports.
type CredentialRevocationHooks struct {
	mu     sync.Mutex
	sealed bool
	byID   map[string]access.CredentialRevocationHook
}

func NewCredentialRevocationHooks() *CredentialRevocationHooks {
	return &CredentialRevocationHooks{}
}

func (*CredentialRevocationHooks) CredentialRevocationHookID(h access.CredentialRevocationHook) string {
	return h.ID
}

func (c *CredentialRevocationHooks) AddCredentialRevocationHook(h access.CredentialRevocationHook) error {
	if c == nil {
		return errors.New("nil credential revocation hooks registry")
	}
	id := strings.TrimSpace(h.ID)
	if id == "" || h.RevokeAccountCredentials == nil {
		return errors.New("invalid credential revocation hook")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sealed {
		return errors.New("credential revocation hooks registry is already sealed")
	}
	if c.byID == nil {
		c.byID = make(map[string]access.CredentialRevocationHook)
	}
	if _, dup := c.byID[id]; dup {
		return errors.New("duplicate credential revocation hook id")
	}
	h.ID = id
	c.byID[id] = h
	return nil
}

// Seal freezes the registry and returns all hooks sorted deterministically by ID.
func (c *CredentialRevocationHooks) Seal() []access.CredentialRevocationHook {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sealed = true
	out := make([]access.CredentialRevocationHook, 0, len(c.byID))
	for _, id := range slices.Sorted(maps.Keys(c.byID)) {
		out = append(out, c.byID[id])
	}
	return out
}

// RunCredentialRevocations invokes every sealed hook for accountID and joins any errors.
func RunCredentialRevocations(ctx context.Context, hooks []access.CredentialRevocationHook, accountID, reason string, atMillis int64) error {
	var errs []error
	for _, hook := range hooks {
		if hook.RevokeAccountCredentials == nil {
			continue
		}
		if err := hook.RevokeAccountCredentials(ctx, accountID, reason, atMillis); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
