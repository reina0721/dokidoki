// Package signal provides canonical peer IP normalization, subnet prefix extraction,
// User-Agent fingerprinting, and actor key helpers shared across riskcontrol.
package signal

import (
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/netip"
	"strings"
)

const maxUserAgentLen = 512

// NormalizeRemotePeer strips any port, brackets, or proxy whitespace and canonicalizes IPv4-mapped IPv6.
func NormalizeRemotePeer(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if comma := strings.IndexByte(s, ','); comma >= 0 {
		s = strings.TrimSpace(s[:comma])
	}
	if host, _, err := net.SplitHostPort(s); err == nil {
		s = strings.TrimSpace(host)
	}
	s = strings.TrimPrefix(s, "[")
	s = strings.TrimSuffix(s, "]")
	if addr, err := netip.ParseAddr(s); err == nil {
		return addr.Unmap().String()
	}
	return s
}

// PeerPrefix returns the canonical /24 CIDR for IPv4 or /48 CIDR for IPv6 peers.
func PeerPrefix(raw string) string {
	peer := NormalizeRemotePeer(raw)
	if peer == "" {
		return ""
	}
	addr, err := netip.ParseAddr(peer)
	if err != nil {
		return ""
	}
	addr = addr.Unmap()
	if addr.Is4() {
		return netip.PrefixFrom(addr, 24).Masked().String()
	}
	if addr.Is6() {
		return netip.PrefixFrom(addr, 48).Masked().String()
	}
	return ""
}

// CleanUserAgent trims and bounds a raw User-Agent header value.
func CleanUserAgent(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) > maxUserAgentLen {
		s = s[:maxUserAgentLen]
	}
	return s
}

// UAFingerprint returns a deterministic 32-hex-char fingerprint for a User-Agent string.
// Empty User-Agent headers hash to a stable sentinel so headless clients omitting UA still cluster together.
func UAFingerprint(raw string) string {
	norm := strings.ToLower(CleanUserAgent(raw))
	if norm == "" {
		norm = "<empty-ua>"
	}
	sum := sha256.Sum256([]byte(norm))
	return hex.EncodeToString(sum[:16])
}

// AccountActorKey returns the canonical quarantine key for an account ID.
func AccountActorKey(accountID string) string {
	id := strings.TrimSpace(accountID)
	if id == "" {
		return ""
	}
	return "account:" + id
}

// PeerActorKey returns the canonical quarantine key for a peer IP address.
func PeerActorKey(remotePeer string) string {
	peer := NormalizeRemotePeer(remotePeer)
	if peer == "" {
		return ""
	}
	return "peer:" + peer
}

// PrefixActorKey returns the canonical quarantine key for a subnet prefix.
func PrefixActorKey(prefix string) string {
	p := strings.TrimSpace(prefix)
	if p == "" {
		return ""
	}
	return "prefix:" + p
}

// ActorLookupKeys returns all non-empty quarantine lookup keys (account, peer, subnet prefix)
// associated with a request actor.
func ActorLookupKeys(remotePeer, accountID string) []string {
	keys := make([]string, 0, 3)
	if k := AccountActorKey(accountID); k != "" {
		keys = append(keys, k)
	}
	if k := PeerActorKey(remotePeer); k != "" {
		keys = append(keys, k)
	}
	if k := PrefixActorKey(PeerPrefix(remotePeer)); k != "" {
		keys = append(keys, k)
	}
	return keys
}
