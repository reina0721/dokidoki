package verification

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"testing"
	"time"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	settings "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type prepared struct{ api.DeliveryRepository }

func (prepared) Prepare(context.Context) error { return nil }

type mailSection map[string]string

func (s mailSection) Lookup(key string) (string, bool) { v, ok := s[key]; return v, ok }

func TestMailExpiryCopyConfig(t *testing.T) {
	const key = "VERIFICATION_MAIL_EXPIRY_COPY"
	for _, tc := range []struct {
		fields mailSection
		want   string
	}{
		{mailSection{}, "v1"},
		{mailSection{key: ""}, "v1"},
		{mailSection{key: "v1"}, "v1"},
		{mailSection{key: "v2"}, "v2"},
		{mailSection{key: "V2"}, ""},
		{mailSection{key: " v2"}, ""},
		{mailSection{key: "fixture-private-version"}, ""},
	} {
		cfg, err := LoadMail(t.Context(), tc.fields)
		if tc.want != "" {
			if err != nil || cfg.ExpiryCopy != tc.want {
				t.Fatalf("want copy version %s, got %s: %v", tc.want, cfg.ExpiryCopy, err)
			}
			continue
		}
		requireFieldError := func(err error) {
			t.Helper()
			f, ok := errors.AsType[*configport.FieldError](err)
			if !ok || f.Field != key || err.Error() != "invalid configuration field "+key {
				t.Fatal("invalid version must fail with only its owner field name")
			}
		}
		requireFieldError(err)
		sink := new(unitSink)
		port, err := BindMailSender(MailInputs{Units: sink, Settings: MailSettings{ExpiryCopy: tc.fields[key]}})
		requireFieldError(err)
		if port != nil || sink.unit.ID != "" {
			t.Fatal("invalid settings published a sender or a lifecycle unit")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := LoadMail(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled configuration load read its source")
	}
}

func TestMailExpiryWarningsAtStartup(t *testing.T) {
	const general = "general verification email expiry copy mismatch"
	const factor = "two-factor verification email expiry copy mismatch"
	for _, tc := range []struct {
		name                  string
		version               string
		generalTTL, factorTTL time.Duration
		silent                bool
		want                  []string
	}{
		{name: "default"},
		{name: "legacy-general", generalTTL: 75 * time.Millisecond, want: []string{general}},
		{name: "legacy-2fa", version: "v1", factorTTL: 29 * time.Minute, want: []string{factor}},
		{name: "legacy-both", version: "v1", generalTTL: time.Second, factorTTL: time.Hour, want: []string{general, factor}},
		{name: "matching", version: "v1", generalTTL: 30 * time.Minute, factorTTL: 30 * time.Minute},
		{name: "actual-expiry", version: "v2", generalTTL: time.Second, factorTTL: time.Hour},
		{name: "optional-logger", generalTTL: time.Second, factorTTL: time.Hour, silent: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			var log *slog.Logger
			if !tc.silent {
				log = slog.New(slog.NewJSONHandler(&buf, nil))
			}
			cfg := Settings{Email: settings.CodeLimits{TTL: tc.generalTTL}, FactorEmail: settings.CodeLimits{TTL: tc.factorTTL}}
			p, err := BindRuntimeClock(RuntimeInputs{Settings: cfg, Repository: struct{ api.FactorStorage }{}})
			if err != nil {
				t.Fatal(err)
			}
			sink := new(unitSink)
			sender, err := BindMailSender(MailInputs{Units: sink, Settings: MailSettings{ExpiryCopy: tc.version}, Runtime: p, Templates: new(Templates), Logger: log, Storage: prepared{}})
			if err != nil || sender == nil || buf.Len() != 0 || sink.unit.ID != "domains.verification.mail" {
				t.Fatal("binding must publish the sender without issuing startup diagnostics", err)
			}
			app, err := host.New(host.Plan{Units: []host.Unit{sink.unit}}, host.Options{})
			if err != nil {
				t.Fatal(err)
			}
			if err := app.Start(t.Context()); err != nil {
				t.Fatal(err)
			}
			if err := app.Stop(t.Context()); err != nil {
				t.Fatal(err)
			}
			got := map[string]int{}
			decoder := json.NewDecoder(&buf)
			for decoder.More() {
				var row map[string]any
				if err := decoder.Decode(&row); err != nil {
					t.Fatal(err)
				}
				message, ok := row["msg"].(string)
				if !ok || row["level"] != "WARN" || len(row) != 3 {
					t.Fatal("startup diagnostics may only contain a static warning and its timestamp")
				}
				got[message]++
			}
			want := map[string]int{}
			for _, msg := range tc.want {
				want[msg]++
			}
			if !maps.Equal(got, want) {
				t.Fatalf("got warnings %v, want %v", got, want)
			}
		})
	}
}
