package maintenance

import (
	"bytes"
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

type env map[string]string

func (e env) Lookup(key string) (string, bool) { value, ok := e[key]; return value, ok }

func TestMaintenanceConfigPreservesAliasesAndRejectsConflicts(t *testing.T) {
	tests := []struct {
		name        string
		values      env
		mode, field string
	}{
		{"default", nil, "inspect", ""},
		{"legacy empty mode", env{"MONGO_MAINTENANCE_MODE": ""}, "", "MONGO_MAINTENANCE_MODE"},
		{"explicit empty mode", env{"MAINTENANCE_MODE": ""}, "", "MAINTENANCE_MODE"},
		{"equal mode", env{"MONGO_MAINTENANCE_MODE": "plan", "MAINTENANCE_MODE": "plan"}, "plan", ""},
		{"different modes", env{"MONGO_MAINTENANCE_MODE": "apply", "MAINTENANCE_MODE": "plan"}, "", "MAINTENANCE_MODE"},
		{"explicit empty report conflicts", env{"MONGO_MAINTENANCE_REPORT": "accounts", "MAINTENANCE_REPORT": ""}, "", "MAINTENANCE_REPORT"},
		{"old repair on inspect", env{"MONGO_MAINTENANCE_REPAIR": "accounts.uid"}, "", "MONGO_MAINTENANCE_REPAIR"},
		{"standard report on plan", env{"MAINTENANCE_MODE": "plan", "MAINTENANCE_REPORT": "accounts"}, "", "MAINTENANCE_REPORT"},
		{"old unknown repair", env{"MAINTENANCE_MODE": "plan", "MONGO_MAINTENANCE_REPAIR": "unknown"}, "", "MONGO_MAINTENANCE_REPAIR"},
		{"standard unknown report", env{"MONGO_MAINTENANCE_MODE": "retention", "MAINTENANCE_REPORT": "unknown"}, "", "MAINTENANCE_REPORT"},
		{"repair selector conflict", env{"MONGO_MAINTENANCE_MODE": "apply", "MONGO_MAINTENANCE_REPAIR": "accounts.uid", "MAINTENANCE_REPAIR": "comments.floor"}, "", "MAINTENANCE_REPAIR"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := Load(t.Context(), tc.values)
			if err == nil && tc.field != "" {
				_, err = Job(cfg, nil, new(Inspections), new(Repairs), new(Reports), nil, new(bytes.Buffer))
			}
			if tc.field != "" {
				var field *config.FieldError
				if !errors.As(err, &field) || field.Field != tc.field {
					t.Fatalf("got %v, want field %s", err, tc.field)
				}
			} else if err != nil || cfg.Mode != tc.mode {
				t.Fatalf("got %+v, %v", cfg, err)
			}
		})
	}
}
