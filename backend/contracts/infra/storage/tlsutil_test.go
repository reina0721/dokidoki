package storage_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"syscall"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

func generateTestCertPEM(t *testing.T) (certPEM, keyPEM string) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "storage.internal"},
		DNSNames:              []string{"storage.internal"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	cBuf := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	kBytes, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	kBuf := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kBytes})
	return string(cBuf), string(kBuf)
}

func TestBuildClientTLSConfigFlexibleFourTiers(t *testing.T) {
	certPEM, keyPEM := generateTestCertPEM(t)

	// 1. Auto mode without forced TLS or custom material stays unforced (nil) for plain endpoints.
	cfg, mode, err := storage.BuildClientTLSConfig(storage.Endpoint{URI: "http://10.0.0.8:9000"}, "10.0.0.8:9000", false)
	if err != nil || mode != storage.TLSModeAuto || cfg != nil {
		t.Fatalf("auto cleartext expected nil config, got cfg=%v mode=%s err=%v", cfg, mode, err)
	}

	// 2. Insecure self-signed mode builds TLS config with InsecureSkipVerify=true even when forceTLS=false.
	cfg, mode, err = storage.BuildClientTLSConfig(storage.Endpoint{
		Options: map[string]string{"tlsMode": "insecure"},
	}, "node.example.internal:9200", true)
	if err != nil || mode != storage.TLSModeInsecure || cfg == nil || !cfg.InsecureSkipVerify {
		t.Fatalf("insecure mode expected InsecureSkipVerify=true, got cfg=%+v mode=%s err=%v", cfg, mode, err)
	}
	if cfg.ServerName != "node.example.internal" {
		t.Fatalf("expected stripped ServerName node.example.internal, got %q", cfg.ServerName)
	}

	// 3. Verify-full with base64-encoded CA + mTLS client keypair builds RootCAs and Certificates.
	cfg, mode, err = storage.BuildClientTLSConfig(storage.Endpoint{
		TLSCA:   base64.StdEncoding.EncodeToString([]byte(certPEM)),
		TLSCert: certPEM,
		TLSKey:  keyPEM,
	}, "storage.internal:5432", false)
	if err != nil || mode != storage.TLSModeVerifyFull || cfg == nil {
		t.Fatalf("verify-full with custom CA/mTLS failed: mode=%s err=%v", mode, err)
	}
	if cfg.RootCAs == nil || len(cfg.Certificates) != 1 || cfg.InsecureSkipVerify {
		t.Fatalf("unexpected verify-full TLS config: %+v", cfg)
	}

	// 4. Half-configured mTLS (cert without key) fails fast with clear error.
	if _, _, err := storage.BuildClientTLSConfig(storage.Endpoint{TLSCert: certPEM}, "storage.internal", true); err == nil {
		t.Fatal("expected error when tlsCert is provided without tlsKey")
	}
}

func TestClassifyProbeTransportErrorAndOptionSensitivity(t *testing.T) {
	if stage, code, _ := storage.ClassifyProbeTransportError(&net.DNSError{Err: "no such host", Name: "bad.internal"}); stage != storage.ProbeStageAddress || code != "dns_lookup_failed" {
		t.Fatalf("unexpected DNS classification: %s / %s", stage, code)
	}
	if stage, code, _ := storage.ClassifyProbeTransportError(syscall.ECONNREFUSED); stage != storage.ProbeStageNetwork || code != "connection_refused" {
		t.Fatalf("unexpected ECONNREFUSED classification: %s / %s", stage, code)
	}
	if stage, code, _ := storage.ClassifyProbeTransportError(context.DeadlineExceeded); stage != storage.ProbeStageNetwork || code != "connect_timeout" {
		t.Fatalf("unexpected timeout classification: %s / %s", stage, code)
	}
	if stage, code, _ := storage.ClassifyProbeTransportError(io.EOF); stage != storage.ProbeStageNetwork || code != "gateway_closed_connection" {
		t.Fatalf("unexpected EOF classification: %s / %s", stage, code)
	}
	if stage, code, _ := storage.ClassifyProbeTransportError(tls.RecordHeaderError{Msg: "first record does not look like a TLS handshake"}); stage != storage.ProbeStageTLS || code != "tls_on_cleartext_port" {
		t.Fatalf("unexpected TLS record header classification: %s / %s", stage, code)
	}

	if storage.IsSensitiveStorageOptionKey("accessKeyId") || storage.IsSensitiveStorageOptionKey("keyPrefix") {
		t.Fatal("accessKeyId and keyPrefix are public identifiers and must not be masked as secrets")
	}
	if !storage.IsSensitiveStorageOptionKey("secretAccessKey") || !storage.IsSensitiveStorageOptionKey("apiKey") {
		t.Fatal("secretAccessKey and apiKey must be treated as sensitive secrets")
	}
}
