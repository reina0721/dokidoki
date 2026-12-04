package pool

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"maps"
	"math"
	"math/big"
	"testing"
	"time"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

type sectionMap map[string]string

func (s sectionMap) Lookup(k string) (string, bool) { v, ok := s[k]; return v, ok }

func TestHistoricalClusterSettings(t *testing.T) {
	values := sectionMap{"MONGODB_CLUSTER_HOST": "node1:27017,node2:27017", "MONGODB_NAME": "media", "MONGODB_USERNAME": "reader@example", "MONGODB_PASSWORD": "a:/?%"}
	c, err := Parse(t.Context(), values)
	if err != nil {
		t.Fatal(err)
	}
	if c.URI != "mongodb://node1:27017,node2:27017/" || c.Name != "media" || c.Username != "reader@example" || c.Password != "a:/?%" || c.Timeout != 8*time.Second || c.MaxPoolSize != 100 || c.AppName != "DokiDoki" {
		t.Fatal("incorrect cluster settings")
	}
	for _, kv := range [][2]string{{"MONGODB_TLS_CA_BASE64", "ignored"}, {"MONGODB_TIMEOUT", "0s"}} {
		values[kv[0]] = kv[1]
		if _, err := Parse(t.Context(), values); err == nil {
			t.Error("should reject", kv[0])
		}
		delete(values, kv[0])
	}
}

func TestMongoConfigErrorsIdentifyOnlyDeclaredField(t *testing.T) {
	base := sectionMap{"MONGODB_NAME": "media", "MONGODB_CLUSTER_HOST": "example.test", "MONGODB_USERNAME": "reader", "MONGODB_PASSWORD": "private-fixture"}
	top := time.Duration(math.MaxInt64 / 3)
	for _, tc := range []struct{ key, value string }{
		{"MONGODB_URI", "not-mongo://private-fixture"}, {"MONGODB_URI", "mongodb://reader:private-fixture@localhost/?maxPoolSize=bogus"},
		{"MONGODB_NAME", ""}, {"MONGODB_CLUSTER_HOST", ""}, {"MONGODB_USERNAME", ""}, {"MONGODB_PASSWORD", ""}, {"MONGODB_PROTOCOL", "private-fixture"},
		{"MONGODB_CLUSTER_HOST", "example.test/private-fixture"}, {"MONGODB_TIMEOUT", "private-fixture"}, {"MONGODB_TIMEOUT", "0s"},
		{"MONGODB_TIMEOUT", (top + 1).String()}, {"MONGODB_TIMEOUT", "9223372036854775808ns"},
		{"MONGODB_MAX_POOL_SIZE", "private-fixture"}, {"MONGODB_MAX_POOL_SIZE", "0"}, {"MONGODB_MAX_POOL_SIZE", "4294967296"}, {"MONGODB_MAX_POOL_SIZE", "18446744073709551616"},
	} {
		values := maps.Clone(base)
		values[tc.key] = tc.value
		_, err := Parse(t.Context(), values)
		f, ok := errors.AsType[*configport.FieldError](err)
		if !ok || f.Field != tc.key || err.Error() != "invalid configuration field "+tc.key {
			t.Fatalf("expected a field-only failure for %s", tc.key)
		}
	}
	base["MONGODB_MAX_POOL_SIZE"] = "4294967295"
	base["MONGODB_TIMEOUT"] = top.String()
	c, err := Parse(t.Context(), base)
	if err != nil || c.Timeout != top || c.MaxPoolSize != math.MaxUint32 {
		t.Fatal("valid largest pool size or init budget changed", err)
	}
}

func TestTLSMaterialFields(t *testing.T) {
	pub, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	certificate := &x509.Certificate{SerialNumber: big.NewInt(1)}
	der, err := x509.CreateCertificate(rand.Reader, certificate, certificate, pub, private)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		t.Fatal(err)
	}
	encode := func(kind string, data []byte) string {
		return base64.StdEncoding.EncodeToString(pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: data}))
	}
	const ca, cert, key = "MONGODB_TLS_CA_BASE64", "MONGODB_TLS_CERT_BASE64", "MONGODB_TLS_KEY_BASE64"
	base := sectionMap{"MONGODB_NAME": "media", "MONGODB_URI": "mongodb://example.test/", ca: encode("CERTIFICATE", der), cert: encode("CERTIFICATE", der), key: encode("PRIVATE KEY", keyDER)}
	c, err := Parse(t.Context(), base)
	if err != nil || c.TLS == nil || c.TLS.RootCAs == nil || len(c.TLS.Certificates) != 1 {
		t.Fatal("valid TLS set rejected", err)
	}
	for _, field := range []string{ca, cert, key} {
		for _, value := range []string{"", "private fixture!", "cHJpdmF0ZS1maXh0dXJl"} {
			values := maps.Clone(base)
			values[field] = value
			_, err := Parse(t.Context(), values)
			if f, ok := errors.AsType[*configport.FieldError](err); !ok || f.Field != field || err.Error() != "invalid configuration field "+field {
				t.Fatalf("invalid TLS material did not identify %s safely", field)
			}
		}
	}
}
