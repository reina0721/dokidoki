package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"html"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/oembed/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/oembed/internal/policy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/oembed/internal/registry"
)

const (
	maxDimensionLimit = 16384
	maxRefLen         = 128
	cacheAgeSeconds   = 300
)

var (
	validKindRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
	validRefRe  = regexp.MustCompile(`^[a-zA-Z0-9._:@-]{1,128}$`)
)

// VideoCard matches videos.cards@1 via unnamed struct alias (zero cross-leaf Go import).
type VideoCard = domain.VideoCard

type VideoCards interface {
	BatchByRefs(ctx context.Context, refs []string) (map[string]VideoCard, error)
}

type WorkLookup interface {
	ResolveWork(ctx context.Context, viewerAccountID, kind, id string) (content.WorkSummary, bool, error)
}

type MetadataData struct {
	Kind         string            `json:"kind"`
	ID           string            `json:"id"`
	CanonicalURL string            `json:"canonicalUrl"`
	OEmbedURL    string            `json:"oembedUrl"`
	PublishedAt  string            `json:"publishedAt,omitempty"`
	OpenGraph    map[string]string `json:"openGraph"`
	TwitterCard  map[string]string `json:"twitterCard"`
}

type OEmbedResponse struct {
	Version      string `json:"version"`
	Type         string `json:"type"`
	Title        string `json:"title"`
	AuthorName   string `json:"author_name,omitempty"`
	AuthorURL    string `json:"author_url,omitempty"`
	ProviderName string `json:"provider_name"`
	ProviderURL  string `json:"provider_url"`
	CacheAge     int    `json:"cache_age,omitempty"`
	ThumbnailURL string `json:"thumbnail_url,omitempty"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	HTML         string `json:"html"`
}

type AndroidAssetLinkTarget struct {
	Namespace              string   `json:"namespace"`
	PackageName            string   `json:"package_name"`
	Sha256CertFingerprints []string `json:"sha256_cert_fingerprints"`
}

type AndroidAssetLinkStatement struct {
	Relation []string               `json:"relation"`
	Target   AndroidAssetLinkTarget `json:"target"`
}

type AppleAppLinkDetail struct {
	AppIDs []string `json:"appIDs"`
	Paths  []string `json:"paths"`
}

type AppleAppLinksSection struct {
	Details []AppleAppLinkDetail `json:"details"`
}

type AppleWebCredentialsSection struct {
	Apps []string `json:"apps"`
}

type AppleAppSiteAssociation struct {
	AppLinks       AppleAppLinksSection       `json:"applinks"`
	WebCredentials AppleWebCredentialsSection `json:"webcredentials"`
}

type Handlers struct {
	Providers  *registry.Registry
	Responder  transport.Responder
	RuntimeCfg runtimecfg.Reader
	VideoCards VideoCards
	Works      WorkLookup
	Admission  admission.Policy
	Clock      clock.Source
}

func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodGet, Path: "/.well-known/apple-app-site-association", Handle: http.HandlerFunc(h.getAppleAppSiteAssociation)},
		{Method: http.MethodGet, Path: "/.well-known/assetlinks.json", Handle: http.HandlerFunc(h.getAndroidAssetLinks)},
		{Method: http.MethodGet, Path: "/api/v1/embed/metadata", Handle: http.HandlerFunc(h.getMetadataQuery)},
		{Method: http.MethodGet, Path: "/api/v1/embed/{kind}/{ref}", Handle: http.HandlerFunc(h.getMetadataPath)},
		{Method: http.MethodGet, Path: "/api/v1/oembed", Handle: http.HandlerFunc(h.getOEmbed)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "oembed"
		rt.OperationName = rt.ID
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil)
}

func (h Handlers) admitLookup(w http.ResponseWriter, r *http.Request) (func(), bool) {
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Lookup, admission.Subject{})
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "oembed.rate_limited", nil)
		return nil, false
	}
	return release, true
}

func (h Handlers) getAndroidAssetLinks(w http.ResponseWriter, r *http.Request) {
	release, ok := h.admitLookup(w, r)
	if !ok {
		return
	}
	defer release()

	cfg := policy.Load(r.Context(), h.RuntimeCfg)
	statements := make([]AndroidAssetLinkStatement, 0, 1)
	if cfg.AndroidPackageName != "" && len(cfg.AndroidSha256CertFingerprints) > 0 {
		statements = append(statements, AndroidAssetLinkStatement{
			Relation: []string{
				"delegate_permission/common.handle_all_urls",
				"delegate_permission/common.get_login_creds",
			},
			Target: AndroidAssetLinkTarget{
				Namespace:              "android_app",
				PackageName:            cfg.AndroidPackageName,
				Sha256CertFingerprints: cfg.AndroidSha256CertFingerprints,
			},
		})
	}
	h.writeRawPublicJSON(w, r, statements)
}

func (h Handlers) getAppleAppSiteAssociation(w http.ResponseWriter, r *http.Request) {
	release, ok := h.admitLookup(w, r)
	if !ok {
		return
	}
	defer release()

	cfg := policy.Load(r.Context(), h.RuntimeCfg)
	details := make([]AppleAppLinkDetail, 0, 1)
	apps := make([]string, 0, len(cfg.AppleAppIDs))
	if len(cfg.AppleAppIDs) > 0 {
		apps = append(apps, cfg.AppleAppIDs...)
		details = append(details, AppleAppLinkDetail{
			AppIDs: apps,
			Paths:  cfg.AppleUniversalLinkPaths,
		})
	}
	doc := AppleAppSiteAssociation{
		AppLinks:       AppleAppLinksSection{Details: details},
		WebCredentials: AppleWebCredentialsSection{Apps: apps},
	}
	h.writeRawPublicJSON(w, r, doc)
}

func (h Handlers) writeRawPublicJSON(w http.ResponseWriter, r *http.Request, doc any) {
	payload, err := json.Marshal(doc)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "oembed.service_unavailable")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%d", cacheAgeSeconds))
	if h.Clock != nil {
		w.Header().Set("Date", clock.Now(h.Clock).UTC().Format(http.TimeFormat))
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload)
}

func (h Handlers) getMetadataQuery(w http.ResponseWriter, r *http.Request) {
	release, ok := h.admitLookup(w, r)
	if !ok {
		return
	}
	defer release()

	cfg := policy.Load(r.Context(), h.RuntimeCfg)
	q := r.URL.Query()
	rawURL := strings.TrimSpace(q.Get("url"))
	var kind, ref string
	if rawURL != "" {
		parsedKind, parsedRef, status, code := h.parseTargetURL(rawURL, cfg)
		if code != "" {
			h.writeErr(w, r, status, code)
			return
		}
		kind, ref = parsedKind, parsedRef
	} else {
		kind = normalizeKind(q.Get("kind"))
		ref = strings.TrimSpace(q.Get("ref"))
		if !validKindAndRef(kind, ref) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "oembed.invalid_input")
			return
		}
	}

	h.serveMetadata(w, r, cfg, kind, ref)
}

func (h Handlers) getMetadataPath(w http.ResponseWriter, r *http.Request) {
	release, ok := h.admitLookup(w, r)
	if !ok {
		return
	}
	defer release()

	cfg := policy.Load(r.Context(), h.RuntimeCfg)
	kind := normalizeKind(r.PathValue("kind"))
	ref := strings.TrimSpace(r.PathValue("ref"))
	if !validKindAndRef(kind, ref) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "oembed.invalid_input")
		return
	}
	h.serveMetadata(w, r, cfg, kind, ref)
}

func (h Handlers) serveMetadata(w http.ResponseWriter, r *http.Request, cfg policy.Config, kind, ref string) {
	meta, found, err := h.resolveMetadata(r.Context(), cfg, kind, ref)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "oembed.service_unavailable")
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "oembed.not_found")
		return
	}

	data := buildMetadataData(cfg, meta)
	w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%d", cacheAgeSeconds))
	h.Responder.OK(w, r, data)
}

func (h Handlers) getOEmbed(w http.ResponseWriter, r *http.Request) {
	release, ok := h.admitLookup(w, r)
	if !ok {
		return
	}
	defer release()

	q := r.URL.Query()
	format := strings.ToLower(strings.TrimSpace(q.Get("format")))
	if format != "" && format != "json" {
		h.writeErr(w, r, http.StatusNotImplemented, "oembed.unsupported_format")
		return
	}

	maxWidth, ok := parseOptionalPositiveDim(q.Get("maxwidth"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "oembed.invalid_dimensions")
		return
	}
	maxHeight, ok := parseOptionalPositiveDim(q.Get("maxheight"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "oembed.invalid_dimensions")
		return
	}

	cfg := policy.Load(r.Context(), h.RuntimeCfg)
	rawURL := strings.TrimSpace(q.Get("url"))
	if rawURL == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "oembed.invalid_url")
		return
	}
	kind, ref, status, code := h.parseTargetURL(rawURL, cfg)
	if code != "" {
		h.writeErr(w, r, status, code)
		return
	}

	meta, found, err := h.resolveMetadata(r.Context(), cfg, kind, ref)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "oembed.service_unavailable")
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "oembed.not_found")
		return
	}

	resp := buildOEmbedResponse(cfg, meta, maxWidth, maxHeight)
	payload, err := json.Marshal(resp)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "oembed.service_unavailable")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%d", cacheAgeSeconds))
	if h.Clock != nil {
		w.Header().Set("Date", clock.Now(h.Clock).UTC().Format(http.TimeFormat))
	}
	w.WriteHeader(http.StatusOK)
	if _, writeErr := w.Write(payload); writeErr != nil {
		return
	}
}

func (h Handlers) parseTargetURL(rawURL string, cfg policy.Config) (kind, ref string, status int, errCode string) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", "", http.StatusUnprocessableEntity, "oembed.invalid_url"
	}
	if u.Scheme != "" || u.Host != "" {
		scheme := strings.ToLower(u.Scheme)
		if (scheme != "http" && scheme != "https") || u.Host == "" {
			return "", "", http.StatusUnprocessableEntity, "oembed.invalid_url"
		}
		origin := scheme + "://" + strings.ToLower(u.Host)
		if !cfg.OriginAllowed(origin) {
			return "", "", http.StatusForbidden, "oembed.origin_not_allowed"
		}
	}
	segments := splitNonEmptyPath(u.Path)
	if len(segments) < 2 {
		return "", "", http.StatusUnprocessableEntity, "oembed.invalid_url"
	}
	// Accept /<kind>/<ref> or /embed/<kind>/<ref>
	if segments[0] == "embed" && len(segments) >= 3 {
		segments = segments[1:]
	}
	kind = normalizeKind(segments[0])
	ref = strings.TrimSpace(segments[1])
	if !validKindAndRef(kind, ref) {
		return "", "", http.StatusUnprocessableEntity, "oembed.invalid_url"
	}
	return kind, ref, 0, ""
}

func splitNonEmptyPath(p string) []string {
	parts := strings.Split(p, "/")
	out := make([]string, 0, len(parts))
	for _, seg := range parts {
		if s := strings.TrimSpace(seg); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func normalizeKind(raw string) string {
	k := strings.ToLower(strings.TrimSpace(raw))
	switch k {
	case "v", "video", "videos":
		return "video"
	case "moment", "moments":
		return "moment"
	case "article", "articles":
		return "article"
	case "collection", "collections":
		return "collection"
	case "user", "users":
		return "user"
	default:
		return k
	}
}

func pluralKindPath(kind string) string {
	switch kind {
	case "video":
		return "videos"
	case "moment":
		return "moments"
	case "article":
		return "articles"
	case "collection":
		return "collections"
	case "user":
		return "users"
	default:
		return kind
	}
}

func validKindAndRef(kind, ref string) bool {
	if kind == "" || ref == "" || len(ref) > maxRefLen {
		return false
	}
	return validKindRe.MatchString(kind) && validRefRe.MatchString(ref)
}

func parseOptionalPositiveDim(raw string) (int, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, true
	}
	n, err := strconv.Atoi(trimmed)
	if err != nil || n < 1 || n > maxDimensionLimit {
		return 0, false
	}
	return n, true
}

func (h Handlers) resolveMetadata(ctx context.Context, cfg policy.Config, kind, ref string) (content.EmbedMetadata, bool, error) {
	// 1. Prefer passive embed.metadata@1 provider when contributed.
	if h.Providers != nil {
		if meta, found, err := h.Providers.Resolve(ctx, kind, ref); err != nil {
			return content.EmbedMetadata{}, false, err
		} else if found {
			return normalizeMetadata(cfg, kind, ref, meta), true, nil
		}
	}

	// 2. Built-in fallback for videos via optional videos.cards@1.
	if kind == "video" && h.VideoCards != nil {
		cards, err := h.VideoCards.BatchByRefs(ctx, []string{ref})
		if err != nil {
			return content.EmbedMetadata{}, false, err
		}
		card, ok := matchVideoCard(cards, ref)
		if ok {
			canonRef := card.VideoUUID
			if card.VideoID > 0 {
				canonRef = strconv.FormatInt(card.VideoID, 10)
			}
			if canonRef == "" {
				canonRef = ref
			}
			authorName := ""
			authorPath := ""
			if card.AuthorUID > 0 {
				authorName = fmt.Sprintf("UID %d", card.AuthorUID)
				authorPath = fmt.Sprintf("/users/%d", card.AuthorUID)
			}
			meta := content.EmbedMetadata{
				Kind:          "video",
				ID:            firstNonEmpty(card.VideoUUID, canonRef),
				CanonicalPath: "/videos/" + url.PathEscape(canonRef),
				Title:         card.Title,
				Description:   card.Title,
				AuthorName:    authorName,
				AuthorPath:    authorPath,
				ThumbnailURL:  card.Cover,
				Width:         cfg.DefaultWidth,
				Height:        cfg.DefaultHeight,
				OEmbedType:    "video",
			}
			return normalizeMetadata(cfg, kind, ref, meta), true, nil
		}
	}

	// 3. Built-in fallback for moments, articles, and other space works via optional space.work-lookup@1.
	if h.Works != nil {
		work, found, err := h.Works.ResolveWork(ctx, "", kind, ref)
		if err != nil {
			return content.EmbedMetadata{}, false, err
		}
		if found && isPublicVisibility(work.Visibility) {
			canonRef := firstNonEmpty(work.ShortCode, work.ID, ref)
			authorName := ""
			authorPath := ""
			if work.AuthorUID > 0 {
				authorName = fmt.Sprintf("UID %d", work.AuthorUID)
				authorPath = fmt.Sprintf("/users/%d", work.AuthorUID)
			}
			oembedType := "rich"
			if kind == "video" {
				oembedType = "video"
			}
			meta := content.EmbedMetadata{
				Kind:          firstNonEmpty(work.Kind, kind),
				ID:            firstNonEmpty(work.ID, ref),
				CanonicalPath: "/" + pluralKindPath(kind) + "/" + url.PathEscape(canonRef),
				Title:         work.Title,
				Description:   work.Summary,
				AuthorName:    authorName,
				AuthorPath:    authorPath,
				ThumbnailURL:  work.CoverURL,
				Width:         cfg.DefaultWidth,
				Height:        cfg.DefaultHeight,
				OEmbedType:    oembedType,
				PublishedAt:   work.CreatedAt,
			}
			return normalizeMetadata(cfg, kind, ref, meta), true, nil
		}
	}

	return content.EmbedMetadata{}, false, nil
}

func matchVideoCard(cards map[string]VideoCard, ref string) (VideoCard, bool) {
	if len(cards) == 0 {
		return VideoCard{}, false
	}
	if c, ok := cards[ref]; ok {
		return c, true
	}
	for _, c := range cards {
		if c.VideoUUID == ref || (c.VideoID > 0 && strconv.FormatInt(c.VideoID, 10) == ref) {
			return c, true
		}
	}
	if len(cards) == 1 {
		for _, c := range cards {
			return c, true
		}
	}
	return VideoCard{}, false
}

func isPublicVisibility(vis string) bool {
	v := strings.ToLower(strings.TrimSpace(vis))
	return v == "" || v == "public"
}

func normalizeMetadata(cfg policy.Config, kind, ref string, meta content.EmbedMetadata) content.EmbedMetadata {
	if meta.Kind == "" {
		meta.Kind = kind
	}
	if meta.ID == "" {
		meta.ID = ref
	}
	if meta.CanonicalPath == "" {
		meta.CanonicalPath = "/" + pluralKindPath(meta.Kind) + "/" + url.PathEscape(meta.ID)
	}
	if !strings.HasPrefix(meta.CanonicalPath, "/") {
		meta.CanonicalPath = "/" + meta.CanonicalPath
	}
	if meta.Width <= 0 {
		meta.Width = cfg.DefaultWidth
	}
	if meta.Height <= 0 {
		meta.Height = cfg.DefaultHeight
	}
	if meta.OEmbedType == "" {
		switch meta.Kind {
		case "video":
			meta.OEmbedType = "video"
		case "moment", "article":
			meta.OEmbedType = "rich"
		default:
			meta.OEmbedType = "link"
		}
	}
	return meta
}

func absoluteURL(baseURL, rawPath string) string {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return ""
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return trimmed
	}
	base := strings.TrimRight(baseURL, "/")
	if !strings.HasPrefix(trimmed, "/") {
		trimmed = "/" + trimmed
	}
	return base + trimmed
}

func buildMetadataData(cfg policy.Config, meta content.EmbedMetadata) MetadataData {
	canonicalURL := absoluteURL(cfg.ProviderURL, meta.CanonicalPath)
	oembedURL := strings.TrimRight(cfg.ProviderURL, "/") + "/api/v1/oembed?url=" + url.QueryEscape(canonicalURL) + "&format=json"
	thumbURL := absoluteURL(cfg.ProviderURL, meta.ThumbnailURL)
	playerURL := strings.TrimRight(cfg.ProviderURL, "/") + "/embed/" + url.PathEscape(meta.Kind) + "/" + url.PathEscape(meta.ID)

	ogType := "website"
	twitterCardType := "summary"
	switch meta.Kind {
	case "video":
		ogType = "video.other"
		twitterCardType = "player"
	case "article", "moment":
		ogType = "article"
		if thumbURL != "" {
			twitterCardType = "summary_large_image"
		}
	default:
		if thumbURL != "" {
			twitterCardType = "summary_large_image"
		}
	}

	og := map[string]string{
		"og:type":      ogType,
		"og:title":     meta.Title,
		"og:url":       canonicalURL,
		"og:site_name": cfg.ProviderName,
	}
	if meta.Description != "" {
		og["og:description"] = meta.Description
	}
	if thumbURL != "" {
		og["og:image"] = thumbURL
	}
	if meta.Kind == "video" {
		og["og:video:url"] = playerURL
		og["og:video:width"] = strconv.Itoa(meta.Width)
		og["og:video:height"] = strconv.Itoa(meta.Height)
	}

	tw := map[string]string{
		"twitter:card":  twitterCardType,
		"twitter:title": meta.Title,
	}
	if meta.Description != "" {
		tw["twitter:description"] = meta.Description
	}
	if thumbURL != "" {
		tw["twitter:image"] = thumbURL
	}
	if meta.Kind == "video" {
		tw["twitter:player"] = playerURL
		tw["twitter:player:width"] = strconv.Itoa(meta.Width)
		tw["twitter:player:height"] = strconv.Itoa(meta.Height)
	}

	publishedAt := ""
	if meta.PublishedAt > 0 {
		publishedAt = time.UnixMilli(meta.PublishedAt).UTC().Format(time.RFC3339)
		og["article:published_time"] = publishedAt
	}

	return MetadataData{
		Kind:         meta.Kind,
		ID:           meta.ID,
		CanonicalURL: canonicalURL,
		OEmbedURL:    oembedURL,
		PublishedAt:  publishedAt,
		OpenGraph:    og,
		TwitterCard:  tw,
	}
}

func clampDimensions(width, height, maxWidth, maxHeight int) (int, int) {
	w := max(width, 1)
	h := max(height, 1)
	if maxWidth > 0 && w > maxWidth {
		h = max(1, int(math.Round(float64(h)*float64(maxWidth)/float64(w))))
		w = maxWidth
	}
	if maxHeight > 0 && h > maxHeight {
		w = max(1, int(math.Round(float64(w)*float64(maxHeight)/float64(h))))
		h = maxHeight
	}
	return w, h
}

func buildOEmbedResponse(cfg policy.Config, meta content.EmbedMetadata, maxWidth, maxHeight int) OEmbedResponse {
	w, h := clampDimensions(meta.Width, meta.Height, maxWidth, maxHeight)
	embedSrc := strings.TrimRight(cfg.ProviderURL, "/") + "/embed/" + url.PathEscape(meta.Kind) + "/" + url.PathEscape(meta.ID)
	iframeHTML := fmt.Sprintf(
		`<iframe src="%s" width="%d" height="%d" frameborder="0" allowfullscreen referrerpolicy="strict-origin-when-cross-origin" title="%s"></iframe>`,
		html.EscapeString(embedSrc),
		w,
		h,
		html.EscapeString(meta.Title),
	)
	return OEmbedResponse{
		Version:      "1.0",
		Type:         meta.OEmbedType,
		Title:        meta.Title,
		AuthorName:   meta.AuthorName,
		AuthorURL:    absoluteURL(cfg.ProviderURL, meta.AuthorPath),
		ProviderName: cfg.ProviderName,
		ProviderURL:  cfg.ProviderURL,
		CacheAge:     cacheAgeSeconds,
		ThumbnailURL: absoluteURL(cfg.ProviderURL, meta.ThumbnailURL),
		Width:        w,
		Height:       h,
		HTML:         iframeHTML,
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
