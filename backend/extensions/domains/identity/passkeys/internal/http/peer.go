package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/geoip"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/passkeys/api"
)

func extractSessionMeta(r *http.Request, peer geoip.PeerExtractor, lookup geoip.Lookup, deviceFingerprint string) api.SessionIssueMeta {
	meta := api.SessionIssueMeta{
		UserAgent:         r.UserAgent(),
		DeviceFingerprint: strings.TrimSpace(deviceFingerprint),
	}
	if peer == nil {
		return meta
	}
	addr, ok := peer.ClientIP(r)
	if !ok || !addr.IsValid() {
		return meta
	}
	masked := peer.SanitizeIP(addr)
	if masked == "" {
		masked = geoip.SanitizeAddr(addr)
	}
	meta.MaskedIP = masked
	sum := sha256.Sum256([]byte(addr.Unmap().String()))
	meta.IPHash = hex.EncodeToString(sum[:])
	if lookup != nil {
		if loc, found, err := lookup.LookupIP(r.Context(), addr, transport.AcceptedLocales(r.Context())); err == nil && found {
			meta.GeoCountry = loc.CountryCode
			meta.GeoRegion = loc.RegionName
			if meta.GeoRegion == "" {
				meta.GeoRegion = loc.CountryName
			}
			meta.GeoCity = loc.CityName
		}
	}
	return meta
}

func preferredLocale(r *http.Request) string {
	accepted := transport.AcceptedLocales(r.Context())
	if len(accepted) > 0 && strings.TrimSpace(accepted[0]) != "" {
		return accepted[0]
	}
	return "en"
}
