package deliveryops

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"testing"
)

type fields map[string]string

func (f fields) Lookup(key string) (string, bool) { v, ok := f[key]; return v, ok }

func TestAcknowledgementRequiresBoundRevisionAndReadCutoff(t *testing.T) {
	const id = "0123456789abcdef01234567"
	const cutoff = "2026-12-02T15:00:00-05:00"
	for _, tc := range []struct {
		input fields
		bad   string
	}{
		{fields{actionKey: "acknowledge", idKey: id, revisionKey: "2"}, beforeKey},
		{fields{actionKey: "acknowledge", idKey: id, beforeKey: cutoff}, revisionKey},
		{fields{actionKey: "list", revisionKey: "2"}, revisionKey},
	} {
		_, err := Load(t.Context(), tc.input)
		var field *config.FieldError
		if !errors.As(err, &field) || field.Field != tc.bad {
			t.Fatal("confirmation gate did not identify the missing or inapplicable field", tc.bad)
		}
	}
	s, err := Load(context.Background(), fields{actionKey: "acknowledge", idKey: id, revisionKey: "2", beforeKey: cutoff})
	if err != nil || s.ID != id || s.Revision != 2 || s.Before.Hour() != 20 {
		t.Fatal("acknowledgement lost revision or UTC cutoff")
	}
}
