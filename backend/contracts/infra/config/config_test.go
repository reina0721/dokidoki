package config_test

import (
	"context"
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

type revision struct {
	number uint64
	mode   string
}

func (r revision) Number() uint64 { return r.number }
func (r revision) Lookup(k string) (string, bool) {
	if k == "MODE" {
		return r.mode, true
	}
	return "", false
}

type updates []revision

func (u updates) Watch(ctx context.Context, apply func(config.Revision) error) error {
	for _, r := range u {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := apply(r); err != nil {
			return err
		}
	}
	return nil
}
func TestRejectedRevisionKeepsLastAcceptedSection(t *testing.T) {
	var src config.Watcher = updates{{1, "active"}, {2, "invalid"}}
	var active config.Revision
	err := src.Watch(t.Context(), func(r config.Revision) error {
		value, _ := r.Lookup("MODE")
		if value != "active" {
			return &config.FieldError{Field: "MODE"}
		}
		active = r
		return nil
	})
	var field *config.FieldError
	if !errors.As(err, &field) || field.Field != "MODE" || active.Number() != 1 {
		t.Fatal(active, err)
	}
	if _, ok := active.Lookup("OTHER_OWNER"); ok {
		t.Fatal("unrelated field visible")
	}
}

func TestDefaultLocalKeyPolicyUnlocksDynamicStoresAndProtectsBootstrap(t *testing.T) {
	policy := config.NewLocalKeyPolicy(nil)
	for _, mustLock := range [][2]string{
		{"bootstrap", "config_store.uri"},
		{"bootstrap", "master_key"},
		{"bootstrap", "cluster_mode"},
	} {
		if !policy.IsLocked(mustLock[0], mustLock[1]) {
			t.Errorf("expected bootstrap key %s.%s to remain locked", mustLock[0], mustLock[1])
		}
	}
	for _, mustUnlock := range [][2]string{
		{"store", "pg_main"},
		{"storage", "bindings"},
		{"system.topology", "stores"},
		{"integrations.objectstorage", "driver"},
		{"integrations.cachestore", "uri"},
	} {
		if policy.IsLocked(mustUnlock[0], mustUnlock[1]) {
			t.Errorf("expected dynamic infrastructure key %s.%s to be unlocked for Console editing", mustUnlock[0], mustUnlock[1])
		}
	}
}
