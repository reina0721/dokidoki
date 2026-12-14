package storage

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"syscall"
)

// TLSMode represents the 4-tier flexible transport security policy ("constraints without compulsion"):
//   - TLSModeAuto ("auto" / "prefer"): negotiate TLS when scheme or server uses TLS; allow cleartext for plain internal/NAT endpoints.
//   - TLSModeDisable ("disable"): explicit cleartext transport without TLS.
//   - TLSModeInsecure ("insecure"): encrypt via TLS 1.2+ while permitting self-signed or internal certificates without hostname/CA rejection.
//   - TLSModeVerifyFull ("verify-full"): strict TLS 1.2+ certificate chain and hostname verification (with optional custom CA and mTLS client keypair).
type TLSMode string

const (
	TLSModeAuto       TLSMode = "auto"
	TLSModeDisable    TLSMode = "disable"
	TLSModeInsecure   TLSMode = "insecure"
	TLSModeVerifyFull TLSMode = "verify-full"
)

// Canonical 5-stage connectivity probe diagnostic stages.
const (
	ProbeStageAddress = "address"
	ProbeStageNetwork = "network"
	ProbeStageTLS     = "tls"
	ProbeStageAuth    = "auth"
	ProbeStageTarget  = "target"
	ProbeStageReady   = "ready"
)

// NormalizeTLSMode maps user or driver option strings onto the 4 canonical TLSMode values.
func NormalizeTLSMode(raw string) TLSMode {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "disable", "disabled", "none", "off", "false", "cleartext":
		return TLSModeDisable
	case "insecure", "skip-verify", "skip_verify", "allow-self-signed", "self-signed", "no-verify":
		return TLSModeInsecure
	case "verify-full", "verify_full", "verify-ca", "verify_ca", "strict":
		return TLSModeVerifyFull
	case "require", "required", "tls", "true", "on":
		// Encrypt transport; if no custom CA is supplied and user explicitly asked for "require"
		// rather than "verify-full", callers can still honor system CAs by default.
		return TLSModeVerifyFull
	default:
		return TLSModeAuto
	}
}

// ResolveTLSMode determines the effective TLSMode from Endpoint options and certificate material.
func ResolveTLSMode(ep Endpoint) TLSMode {
	if len(ep.Options) > 0 {
		if skip := strings.ToLower(strings.TrimSpace(ep.Options["tlsInsecureSkipVerify"])); skip == "true" || skip == "1" {
			return TLSModeInsecure
		}
		for _, k := range []string{"tlsMode", "tls_mode", "sslMode", "sslmode"} {
			if v := strings.TrimSpace(ep.Options[k]); v != "" {
				// Distinguish "require" (encrypt with system CA, or insecure if self-signed toggle set)
				// vs "prefer" / "auto".
				if strings.EqualFold(v, "prefer") || strings.EqualFold(v, "auto") {
					return TLSModeAuto
				}
				return NormalizeTLSMode(v)
			}
		}
	}
	if strings.TrimSpace(ep.TLSCA) != "" || strings.TrimSpace(ep.TLSCert) != "" || strings.TrimSpace(ep.TLSKey) != "" {
		return TLSModeVerifyFull
	}
	return TLSModeAuto
}

// DecodePEMMaterial accepts either literal PEM text ("-----BEGIN ...") or Base64/RawBase64-encoded PEM bytes.
func DecodePEMMaterial(raw string) ([]byte, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, errors.New("empty PEM material")
	}
	if strings.Contains(trimmed, "-----BEGIN ") {
		if block, _ := pem.Decode([]byte(trimmed)); block == nil {
			return nil, errors.New("malformed PEM block")
		}
		return []byte(trimmed), nil
	}
	decoded, err := base64.StdEncoding.DecodeString(trimmed)
	if err != nil {
		decoded, err = base64.RawStdEncoding.DecodeString(trimmed)
		if err != nil {
			return nil, errors.New("certificate material is neither PEM text nor valid base64")
		}
	}
	if block, _ := pem.Decode(decoded); block == nil {
		return nil, errors.New("decoded base64 payload does not contain a valid PEM block")
	}
	return decoded, nil
}

// CleanTLSServerName extracts a bare hostname without port or IPv6 brackets for SNI verification.
func CleanTLSServerName(hostOrAddr string) string {
	trimmed := strings.TrimSpace(hostOrAddr)
	if trimmed == "" {
		return ""
	}
	if h, _, err := net.SplitHostPort(trimmed); err == nil {
		trimmed = h
	}
	return strings.Trim(trimmed, "[]")
}

// BuildClientTLSConfig builds a *tls.Config for ep according to the 4-tier flexible TLS policy.
// When forceTLS is false and the resolved mode is TLSModeDisable (or TLSModeAuto without explicit
// certificate material), nil is returned so cleartext schemes remain unforced.
func BuildClientTLSConfig(ep Endpoint, defaultServerName string, forceTLS bool) (*tls.Config, TLSMode, error) {
	mode := ResolveTLSMode(ep)
	ca := strings.TrimSpace(ep.TLSCA)
	cert := strings.TrimSpace(ep.TLSCert)
	key := strings.TrimSpace(ep.TLSKey)

	if (cert == "") != (key == "") {
		return nil, mode, errors.New("client mutual TLS requires both client certificate (tlsCert) and private key (tlsKey)")
	}

	hasCustomMaterial := ca != "" || cert != ""
	if mode == TLSModeDisable && !hasCustomMaterial && !forceTLS {
		return nil, TLSModeDisable, nil
	}
	if mode == TLSModeAuto && !hasCustomMaterial && !forceTLS {
		return nil, TLSModeAuto, nil
	}

	serverName := CleanTLSServerName(defaultServerName)
	if len(ep.Options) > 0 {
		for _, k := range []string{"tlsServerName", "tls_server_name"} {
			if override := CleanTLSServerName(ep.Options[k]); override != "" {
				serverName = override
				break
			}
		}
	}

	cfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
	}
	if serverName != "" {
		cfg.ServerName = serverName
	}
	if mode == TLSModeInsecure {
		cfg.InsecureSkipVerify = true
	}

	if ca != "" {
		caPEM, err := DecodePEMMaterial(ca)
		if err != nil {
			return nil, mode, fmt.Errorf("invalid trusted CA certificate (tlsCa): %w", err)
		}
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(caPEM) {
			return nil, mode, errors.New("invalid trusted CA certificate (tlsCa): no valid X.509 certificates found")
		}
		cfg.RootCAs = roots
	}

	if cert != "" && key != "" {
		certPEM, err := DecodePEMMaterial(cert)
		if err != nil {
			return nil, mode, fmt.Errorf("invalid client certificate (tlsCert): %w", err)
		}
		keyPEM, err := DecodePEMMaterial(key)
		if err != nil {
			return nil, mode, fmt.Errorf("invalid client private key (tlsKey): %w", err)
		}
		pair, err := tls.X509KeyPair(certPEM, keyPEM)
		if err != nil {
			return nil, mode, fmt.Errorf("client certificate and private key do not match: %w", err)
		}
		cfg.Certificates = []tls.Certificate{pair}
	}

	return cfg, mode, nil
}

// ClassifyProbeTransportError maps low-level network, DNS, timeout, and X.509 handshake errors
// onto one of the 5 probe stages plus an actionable, credential-safe human hint.
func ClassifyProbeTransportError(err error) (stage, hintCode, hint string) {
	if err == nil {
		return ProbeStageReady, "", ""
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return ProbeStageAddress, "dns_lookup_failed",
			"域名无法解析：请检查主机名拼写、容器网络服务名，或对象存储是否误用了虚拟子域名模式（建议开启 Path-Style 路径寻址）。"
	}

	var certVerifyErr *tls.CertificateVerificationError
	var unknownAuth x509.UnknownAuthorityError
	var certInvalid x509.CertificateInvalidError
	var hostErr x509.HostnameError
	var recHdrErr tls.RecordHeaderError
	if errors.As(err, &recHdrErr) {
		return ProbeStageTLS, "tls_on_cleartext_port",
			"协议不匹配：目标端口返回的是明文 HTTP/TCP 响应而非 SSL/TLS，请将地址改为 http:// 或将 SSL 模式设为「明文直连 / 自动协商」。"
	}
	if errors.As(err, &certVerifyErr) || errors.As(err, &unknownAuth) || errors.As(err, &certInvalid) || errors.As(err, &hostErr) {
		return ProbeStageTLS, "tls_certificate_untrusted",
			"SSL/TLS 证书校验未通过：若目标使用内网自签证书，可将 SSL 模式切换为「加密但允许自签证书」，或在下方粘贴受信任的 CA 根证书。"
	}

	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "x509:") || strings.Contains(msg, "tls:") || strings.Contains(msg, "certificate") {
		return ProbeStageTLS, "tls_handshake_failed",
			"SSL/TLS 握手失败：请核对目标端口是否开启了 TLS，或尝试切换为「允许自签证书 / 明文直连」。"
	}
	if strings.Contains(msg, "no such host") || strings.Contains(msg, "server misbehaving") {
		return ProbeStageAddress, "dns_lookup_failed",
			"主机域名解析失败：请核对地址或容器内网服务名是否正确。"
	}
	if errors.Is(err, syscall.ECONNREFUSED) || strings.Contains(msg, "connection refused") {
		return ProbeStageNetwork, "connection_refused",
			"目标端口拒绝连接：请确认远端存储服务已启动、监听在 0.0.0.0（而非仅 127.0.0.1），且防火墙/安全组已放行该端口。"
	}
	if errors.Is(err, context.DeadlineExceeded) || strings.Contains(msg, "i/o timeout") || strings.Contains(msg, "context deadline exceeded") {
		return ProbeStageNetwork, "connect_timeout",
			"网络连接超时：请检查服务器与目标存储之间的防火墙、NAT 端口映射，或适当调大连接超时时间。"
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || strings.Contains(msg, "eof") || strings.Contains(msg, "connection reset") {
		return ProbeStageNetwork, "gateway_closed_connection",
			"远端网关或服务端主动断开了连接：若为 NAT 穿透或自建对象存储，请确认已开启 Path-Style 路径模式，且协议（http/https）与端口匹配。"
	}
	return ProbeStageNetwork, "transport_unreachable",
		"网络传输未就绪：请核对服务地址、端口及网络连通性。"
}

// IsSensitiveStorageOptionKey reports whether an Endpoint.Options key holds secret credential material
// that must be masked in redacted summaries and preserved when omitted during edits.
// Public identifiers such as "accessKeyId" and "keyPrefix" remain visible.
func IsSensitiveStorageOptionKey(key string) bool {
	lk := strings.ToLower(strings.TrimSpace(key))
	switch lk {
	case "accesskeyid", "access_key_id", "keyprefix", "key_prefix", "ssekmskeyid", "sse_kms_key_id":
		return false
	}
	return strings.Contains(lk, "secret") ||
		strings.Contains(lk, "token") ||
		strings.Contains(lk, "password") ||
		strings.Contains(lk, "apikey") ||
		strings.Contains(lk, "api_key") ||
		strings.Contains(lk, "masterkey") ||
		strings.Contains(lk, "master_key") ||
		strings.Contains(lk, "privatekey") ||
		strings.Contains(lk, "private_key") ||
		strings.Contains(lk, "signingkey") ||
		strings.Contains(lk, "signing_key")
}
