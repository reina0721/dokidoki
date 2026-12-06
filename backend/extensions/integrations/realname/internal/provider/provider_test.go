package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realname"
)

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

type countingGate struct {
	calls    int
	failures int
}

func (g *countingGate) Begin(ctx context.Context) (context.Context, func(bool), error) {
	g.calls++
	return ctx, func(failed bool) {
		if failed {
			g.failures++
		}
	}, nil
}

func makeTestPRCID(area, birthYYYYMMDD, seq string) string {
	body := area + birthYYYYMMDD + seq
	weights := [17]int{7, 9, 10, 5, 8, 4, 2, 1, 6, 3, 7, 9, 10, 5, 8, 4, 2}
	sum := 0
	for i := 0; i < 17; i++ {
		sum += int(body[i]-'0') * weights[i]
	}
	return body + string(prcCheckAlphabet[sum%11])
}

func TestLoadSettingsDefaultsAndValidation(t *testing.T) {
	got, err := Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load empty: %v", err)
	}
	if got.Mode != ModeDisabled {
		t.Fatalf("default Mode = %q, want %q", got.Mode, ModeDisabled)
	}

	for _, tc := range []struct {
		name  string
		vals  configport.Values
		field string
	}{
		{"invalid mode", configport.Values{"REALNAME_PROVIDER_MODE": "mock"}, "REALNAME_PROVIDER_MODE"},
		{"invalid endpoint", configport.Values{"REALNAME_PROVIDER_ENDPOINT": "ftp://bad"}, "REALNAME_PROVIDER_ENDPOINT"},
		{"invalid policy", configport.Values{"REALNAME_PROVIDER_DEPENDENCY_POLICY": "{bad"}, "REALNAME_PROVIDER_DEPENDENCY_POLICY"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load(t.Context(), tc.vals)
			var fieldErr *configport.FieldError
			if !errors.As(err, &fieldErr) || fieldErr.Field != tc.field {
				t.Fatalf("expected FieldError(%q), got %v", tc.field, err)
			}
		})
	}
}

func TestDisabledModeReturnsUnavailable(t *testing.T) {
	p := New(Settings{Mode: ModeDisabled}, &http.Client{}, nil, nil)
	_, err := p.Verify(t.Context(), realname.Request{
		FullName:       "张三",
		DocumentType:   "national_id",
		DocumentNumber: makeTestPRCID("110105", "19950510", "001"),
	})
	if !errors.Is(err, realname.ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}

func TestSandboxModeAdultMinorInvalidAndPassport(t *testing.T) {
	clk := fixedClock{now: time.Date(2026, 6, 15, 8, 0, 0, 0, time.UTC)}
	p := New(Settings{Mode: ModeSandbox}, nil, clk, nil)

	// Exactly 18 years old on 2026-06-15 -> Adult = true
	adultID := makeTestPRCID("110105", "20080615", "001")
	res, err := p.Verify(t.Context(), realname.Request{
		FullName:       "欧阳娜娜",
		DocumentType:   "national_id",
		DocumentNumber: adultID,
	})
	if err != nil {
		t.Fatalf("Verify adult: %v", err)
	}
	if !res.Verified || !res.Adult || res.BirthYearMonth != "2008-06" {
		t.Fatalf("unexpected adult result: %+v", res)
	}
	if res.MaskedName != "欧**娜" || !strings.HasPrefix(res.MaskedDocument, "110") || strings.Contains(res.MaskedDocument, "20080615") || strings.Contains(res.ProviderRef, adultID) {
		t.Fatalf("PII masking violated: %+v", res)
	}

	// 1 day shy of 18 -> Adult = false
	minorID := makeTestPRCID("110105", "20080616", "001")
	minorRes, err := p.Verify(t.Context(), realname.Request{
		FullName:       "张三",
		DocumentType:   "national_id",
		DocumentNumber: minorID,
	})
	if err != nil {
		t.Fatalf("Verify minor: %v", err)
	}
	if !minorRes.Verified || minorRes.Adult || minorRes.BirthYearMonth != "2008-06" || minorRes.MaskedName != "张*" {
		t.Fatalf("unexpected minor result: %+v", minorRes)
	}

	// Invalid checksum rejected
	badChecksum := adultID[:17] + fmt.Sprintf("%d", (int(adultID[17]-'0')+1)%10)
	if badChecksum == adultID {
		badChecksum = adultID[:17] + "9"
	}
	if _, err := p.Verify(t.Context(), realname.Request{
		FullName:       "张三",
		DocumentType:   "national_id",
		DocumentNumber: badChecksum,
	}); !errors.Is(err, realname.ErrInvalidDocument) {
		t.Fatalf("expected ErrInvalidDocument on bad checksum, got %v", err)
	}

	// Invalid calendar date (Feb 30) rejected
	badDate := makeTestPRCID("110105", "20000230", "001")
	if _, err := p.Verify(t.Context(), realname.Request{
		FullName:       "张三",
		DocumentType:   "national_id",
		DocumentNumber: badDate,
	}); !errors.Is(err, realname.ErrInvalidDocument) {
		t.Fatalf("expected ErrInvalidDocument on invalid date, got %v", err)
	}

	// Valid passport succeeds
	passRes, err := p.Verify(t.Context(), realname.Request{
		FullName:       "Alice",
		DocumentType:   "passport",
		DocumentNumber: "e12345678",
	})
	if err != nil || !passRes.Verified || !passRes.Adult || passRes.MaskedName != "A***e" || passRes.MaskedDocument != "E12**5678" {
		t.Fatalf("unexpected passport result: %+v err=%v", passRes, err)
	}

	// Invalid passport rejected
	if _, err := p.Verify(t.Context(), realname.Request{
		FullName:       "Alice",
		DocumentType:   "passport",
		DocumentNumber: "ABC",
	}); !errors.Is(err, realname.ErrInvalidDocument) {
		t.Fatalf("expected ErrInvalidDocument on short passport, got %v", err)
	}
}

func TestHTTPModeRequestsAuthGateAndMasking(t *testing.T) {
	var seenAuth string
	var seenBody map[string]string
	mode := "ok"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth = r.Header.Get("Authorization")
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&seenBody) // Mock HTTP server decodes test payload for assertions.
		w.Header().Set("Content-Type", "application/json")
		switch mode {
		case "ok":
			_, _ = w.Write([]byte(`{"verified":true,"adult":true,"birthYearMonth":"1999-11","providerRef":"ext-ref-99"}`)) // Mock server writes JSON response.
		case "rejected":
			_, _ = w.Write([]byte(`{"verified":false,"adult":false,"providerRef":"ext-ref-rej"}`)) // Mock server writes rejection payload.
		case "server_error":
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	defer srv.Close()

	gate := &countingGate{}
	p := New(Settings{
		Mode:     ModeHTTP,
		Endpoint: srv.URL + "/verify",
		APIKey:   "secret-bearer-token",
	}, srv.Client(), nil, gate)

	rawDoc := makeTestPRCID("310101", "19991102", "123")
	res, err := p.Verify(t.Context(), realname.Request{
		FullName:       "王小明",
		DocumentType:   "national_id",
		DocumentNumber: rawDoc,
	})
	if err != nil {
		t.Fatalf("HTTP Verify ok: %v", err)
	}
	if seenAuth != "Bearer secret-bearer-token" || seenBody["fullName"] != "王小明" || seenBody["documentNumber"] != rawDoc {
		t.Fatalf("unexpected upstream request: auth=%q body=%v", seenAuth, seenBody)
	}
	if !res.Verified || !res.Adult || res.BirthYearMonth != "1999-11" || res.ProviderRef != "ext-ref-99" {
		t.Fatalf("unexpected HTTP result: %+v", res)
	}
	if res.MaskedName != "王*明" || strings.Contains(res.MaskedDocument, "19991102") {
		t.Fatalf("raw PII leaked in HTTP result: %+v", res)
	}
	if gate.calls != 1 || gate.failures != 0 {
		t.Fatalf("gate stats after success: %+v", gate)
	}

	// Rejected response maps to ErrRejected without tripping upstream failure counter.
	mode = "rejected"
	rejRes, err := p.Verify(t.Context(), realname.Request{
		FullName:       "王小明",
		DocumentType:   "national_id",
		DocumentNumber: rawDoc,
	})
	if !errors.Is(err, realname.ErrRejected) || rejRes.Verified {
		t.Fatalf("expected ErrRejected, got res=%+v err=%v", rejRes, err)
	}
	if gate.calls != 2 || gate.failures != 0 {
		t.Fatalf("gate stats after rejection: %+v", gate)
	}

	// 502 upstream error maps to ErrUnavailable and increments gate failure counter.
	mode = "server_error"
	if _, err := p.Verify(t.Context(), realname.Request{
		FullName:       "王小明",
		DocumentType:   "national_id",
		DocumentNumber: rawDoc,
	}); !errors.Is(err, realname.ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable on 502, got %v", err)
	}
	if gate.calls != 3 || gate.failures != 1 {
		t.Fatalf("gate stats after 502: %+v", gate)
	}
}
