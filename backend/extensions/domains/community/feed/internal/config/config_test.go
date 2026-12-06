package config

import (
	"context"
	"testing"
)

type fakeReader struct {
	raw []byte
}

func (f fakeReader) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	if ns != Namespace || len(f.raw) == 0 {
		return nil, 0, false, nil
	}
	return f.raw, 1, true, nil
}

func TestConfigDefaultsOverridesAndSchema(t *testing.T) {
	def := Load(context.Background(), nil)
	if def.CelebrityFollowerThreshold != 5000 || def.FanoutBatchSize != 500 || def.MaxUnreadCount != 999 || def.InboxRetentionDays != 30 {
		t.Fatalf("unexpected defaults: %+v", def)
	}

	over := Load(context.Background(), fakeReader{raw: []byte(`{"celebrityFollowerThreshold":250,"fanoutBatchSize":100,"maxUnreadCount":50,"inboxRetentionDays":14}`)})
	if over.CelebrityFollowerThreshold != 250 || over.FanoutBatchSize != 100 || over.MaxUnreadCount != 50 || over.InboxRetentionDays != 14 {
		t.Fatalf("unexpected overrides: %+v", over)
	}

	clamped := Load(context.Background(), fakeReader{raw: []byte(`{"celebrityFollowerThreshold":-1,"fanoutBatchSize":99999,"maxUnreadCount":99999,"inboxRetentionDays":9999}`)})
	if clamped.CelebrityFollowerThreshold != DefaultCelebrityFollowerThreshold ||
		clamped.FanoutBatchSize != MaxFanoutBatchSize ||
		clamped.MaxUnreadCount != MaxUnreadCountLimit ||
		clamped.InboxRetentionDays != MaxInboxRetentionDays {
		t.Fatalf("unexpected clamped settings: %+v", clamped)
	}

	spec := SchemaSpec()
	if spec.Namespace != "feed" || spec.Owner != "domains.feed" || len(spec.Fields) != 4 {
		t.Fatalf("unexpected schema spec: %+v", spec)
	}
}
