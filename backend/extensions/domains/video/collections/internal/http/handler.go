package httpapi

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/collections/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/collections/internal/locales"
)

const (
	coverMaxBytes      int64 = 10 << 20
	maxSeasons               = 50
	maxTotalEpisodes         = 500
	maxTitleRunes            = 120
	maxDescRunes             = 2000
	maxCoverRunes            = 256
	maxSeasonTitleRune       = 120
)

// VideoAccessInfo structurally matches videos.access@1.0.0.
type VideoAccessInfo = struct {
	VideoUUID         string
	VideoID           int64
	ShortCode         string
	AuthorAccountID   string
	AuthorUID         int64
	CoCreatorIDs      []string
	Status            string
	Visibility        string
	AgeRating         string
	YouthPoolApproved bool
	DurationSeconds   float64
	PartIDs           []string
	PartLinks         map[string]string
	CommentPolicyMode string
	CommentMinDays    int
}

type VideoAccessReader interface {
	ResolveAccess(ctx context.Context, ref string) (VideoAccessInfo, bool, error)
	VerifyUnlockToken(ctx context.Context, videoUUID, token string) (bool, error)
}

// VideoCard structurally matches videos.cards@1.0.0.
type VideoCard = struct {
	VideoUUID       string
	VideoID         int64
	Title           string
	Cover           string
	Duration        float64
	AuthorAccountID string
	AuthorUID       int64
}

type VideoCards interface {
	BatchByRefs(ctx context.Context, refs []string) (map[string]VideoCard, error)
}

type ProfileCard = struct {
	AccountID string
	UID       int64
	Username  string
	Nickname  string
	Avatar    string
	Signature string
	Gender    string
}

type ProfileCards interface {
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]ProfileCard, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]ProfileCard, error)
}

type DirectUploadGrant = struct {
	AssetKey  string
	UploadURL string
	Method    string
	Headers   map[string]string
	ExpiresAt int64
}

type PurposeUploadSigner interface {
	SignDirectUpload(ctx context.Context, owner, purpose, contentType string, maxBytes int64) (DirectUploadGrant, error)
}

type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

type Handlers struct {
	Store         api.Store
	VideoAccess   VideoAccessReader
	VideoCards    VideoCards
	Profiles      ProfileCards
	PurposeUpload PurposeUploadSigner
	Guard         Guard
	Responder     transport.Responder
	Admission     admission.Policy
	Clock         clock.Source
}

func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodPost, Path: "/api/v1/video-collections/cover-upload-sessions", Handle: h.Guard.RequireActiveSession(h.createCoverSession)},
		{Method: http.MethodPost, Path: "/api/v1/video-collections", Handle: h.Guard.RequireActiveSession(h.createCollection)},
		{Method: http.MethodGet, Path: "/api/v1/video-collections/{collectionId}", Handle: h.Guard.Optional(h.getCollection)},
		{Method: http.MethodPatch, Path: "/api/v1/video-collections/{collectionId}", Handle: h.Guard.RequireActiveSession(h.updateCollection)},
		{Method: http.MethodDelete, Path: "/api/v1/video-collections/{collectionId}", Handle: h.Guard.RequireActiveSession(h.deleteCollection)},
		{Method: http.MethodPut, Path: "/api/v1/video-collections/{collectionId}/seasons", Handle: h.Guard.RequireActiveSession(h.putSeasons)},
		{Method: http.MethodPut, Path: "/api/v1/video-collections/{collectionId}/subscription", Handle: h.Guard.RequireActiveSession(h.subscribe)},
		{Method: http.MethodDelete, Path: "/api/v1/video-collections/{collectionId}/subscription", Handle: h.Guard.RequireActiveSession(h.unsubscribe)},
		{Method: http.MethodGet, Path: "/api/v1/me/video-collection-subscriptions", Handle: h.Guard.RequireSession(h.listMySubscriptions)},
		{Method: http.MethodGet, Path: "/api/v1/users/{uid}/video-collections", Handle: h.Guard.Optional(h.listUserCollections)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "collections"
		rt.OperationName = rt.ID
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string, details ...transport.FieldError) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil, details...)
}

func normalizeKind(raw string) (string, bool) {
	switch strings.TrimSpace(raw) {
	case "", api.KindCollection:
		return api.KindCollection, true
	case api.KindSeries:
		return api.KindSeries, true
	default:
		return "", false
	}
}

func normalizeVisibility(raw string) (string, bool) {
	switch strings.TrimSpace(raw) {
	case "", api.VisibilityPublic:
		return api.VisibilityPublic, true
	case api.VisibilityPrivate:
		return api.VisibilityPrivate, true
	default:
		return "", false
	}
}

func (h Handlers) validateAndResolveSeasons(ctx context.Context, actorAccountID string, raw []SeasonDTO) ([]api.Season, string) {
	if len(raw) > maxSeasons {
		return nil, "collections.invalid_input"
	}
	seasonNums := make(map[int]struct{}, len(raw))
	totalEpisodes := 0
	out := make([]api.Season, 0, len(raw))
	for i, s := range raw {
		sNum := s.SeasonNumber
		if sNum <= 0 {
			sNum = i + 1
		}
		if _, dup := seasonNums[sNum]; dup {
			return nil, "collections.invalid_input"
		}
		seasonNums[sNum] = struct{}{}
		sTitle := strings.TrimSpace(s.Title)
		if utf8.RuneCountInString(sTitle) > maxSeasonTitleRune {
			return nil, "collections.invalid_input"
		}
		epSeen := make(map[string]struct{}, len(s.Episodes))
		eps := make([]api.Episode, 0, len(s.Episodes))
		for j, ep := range s.Episodes {
			totalEpisodes++
			if totalEpisodes > maxTotalEpisodes {
				return nil, "collections.invalid_input"
			}
			ref := strings.TrimSpace(ep.VideoUUID)
			if ref == "" || utf8.RuneCountInString(ref) > 64 {
				return nil, "collections.invalid_input"
			}
			customTitle := strings.TrimSpace(ep.CustomTitle)
			if utf8.RuneCountInString(customTitle) > maxTitleRunes {
				return nil, "collections.invalid_input"
			}
			resolvedUUID := strings.ToLower(ref)
			if h.VideoAccess != nil {
				info, found, err := h.VideoAccess.ResolveAccess(ctx, ref)
				if err != nil {
					return nil, "collections.service_unavailable"
				}
				if !found {
					return nil, "collections.video_not_found"
				}
				isCreator := info.AuthorAccountID == actorAccountID || slices.Contains(info.CoCreatorIDs, actorAccountID)
				if !isCreator && (info.Status != "published" || info.Visibility == "private") {
					return nil, "collections.video_not_found"
				}
				resolvedUUID = strings.ToLower(info.VideoUUID)
			}
			if _, dup := epSeen[resolvedUUID]; dup {
				return nil, "collections.invalid_input"
			}
			epSeen[resolvedUUID] = struct{}{}
			epNum := ep.EpisodeNumber
			if epNum <= 0 {
				epNum = j + 1
			}
			sortOrder := ep.SortOrder
			if sortOrder <= 0 {
				sortOrder = j + 1
			}
			eps = append(eps, api.Episode{
				VideoUUID:     resolvedUUID,
				EpisodeNumber: epNum,
				SortOrder:     sortOrder,
				CustomTitle:   customTitle,
			})
		}
		out = append(out, api.Season{
			SeasonNumber: sNum,
			Title:        sTitle,
			Episodes:     eps,
		})
	}
	return out, ""
}

func (h Handlers) hydrateCollections(ctx context.Context, rows []api.Collection, subscribedMap map[string]bool) []CollectionData {
	ownerIDs := make([]string, 0, len(rows))
	ownerSeen := make(map[string]struct{}, len(rows))
	videoRefs := make([]string, 0)
	videoSeen := make(map[string]struct{})
	for _, c := range rows {
		if c.OwnerAccountID != "" {
			if _, ok := ownerSeen[c.OwnerAccountID]; !ok {
				ownerSeen[c.OwnerAccountID] = struct{}{}
				ownerIDs = append(ownerIDs, c.OwnerAccountID)
			}
		}
		for _, s := range c.Seasons {
			for _, ep := range s.Episodes {
				if ep.VideoUUID != "" {
					if _, ok := videoSeen[ep.VideoUUID]; !ok {
						videoSeen[ep.VideoUUID] = struct{}{}
						videoRefs = append(videoRefs, ep.VideoUUID)
					}
				}
			}
		}
	}
	var owners map[string]ProfileCard
	if h.Profiles != nil && len(ownerIDs) > 0 {
		if m, err := h.Profiles.BatchByAccountIDs(ctx, ownerIDs); err == nil {
			owners = m
		}
	}
	var cards map[string]VideoCard
	if h.VideoCards != nil && len(videoRefs) > 0 {
		if m, err := h.VideoCards.BatchByRefs(ctx, videoRefs); err == nil {
			cards = m
		}
	}
	out := make([]CollectionData, 0, len(rows))
	for _, c := range rows {
		var owner *ProfileCard
		if o, ok := owners[c.OwnerAccountID]; ok {
			copyO := o
			owner = &copyO
		}
		out = append(out, toCollectionData(c, owner, cards, subscribedMap[c.CollectionID]))
	}
	return out
}

func (h Handlers) createCoverSession(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.PurposeUpload == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "collections.upload_unavailable")
		return
	}
	release, originOK, allowed, retryAfter := admission.BeginSigningWithRetry(r.Context(), h.Admission, admission.VerifiedUUID(p.AccountID))
	if !originOK {
		h.writeErr(w, r, http.StatusForbidden, "collections.origin_denied")
		return
	}
	if !allowed {
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "collections.rate_limited", nil)
		return
	}
	defer release()

	grant, err := h.PurposeUpload.SignDirectUpload(r.Context(), p.AccountID, "collection-cover", "image/*", coverMaxBytes)
	if err != nil || grant.UploadURL == "" || grant.AssetKey == "" {
		h.writeErr(w, r, http.StatusServiceUnavailable, "collections.upload_unavailable")
		return
	}
	expiresAt := formatMillis(grant.ExpiresAt)
	if expiresAt == "" {
		expiresAt = clock.Now(h.Clock).UTC().Add(660 * time.Second).Format(time.RFC3339)
	}
	h.Responder.Created(w, r, CoverUploadGrantData{
		AssetKey:  grant.AssetKey,
		UploadURL: grant.UploadURL,
		Method:    grant.Method,
		Headers:   grant.Headers,
		ExpiresAt: expiresAt,
	})
}

func (h Handlers) createCollection(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "collections.rate_limited", nil)
		return
	}
	defer release()

	var in CreateCollectionRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	kind, ok := normalizeKind(in.Kind)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "collections.invalid_input")
		return
	}
	vis, ok := normalizeVisibility(in.Visibility)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "collections.invalid_input")
		return
	}
	title := strings.TrimSpace(in.Title)
	desc := strings.TrimSpace(in.Description)
	cover := strings.TrimSpace(in.Cover)
	if title == "" || utf8.RuneCountInString(title) > maxTitleRunes || utf8.RuneCountInString(desc) > maxDescRunes || utf8.RuneCountInString(cover) > maxCoverRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "collections.invalid_input")
		return
	}
	seasons, errCode := h.validateAndResolveSeasons(r.Context(), p.AccountID, in.Seasons)
	if errCode != "" {
		status := http.StatusUnprocessableEntity
		if errCode == "collections.video_not_found" {
			status = http.StatusNotFound
		} else if errCode == "collections.service_unavailable" {
			status = http.StatusServiceUnavailable
		}
		h.writeErr(w, r, status, errCode)
		return
	}
	saved, err := h.Store.Create(r.Context(), api.CreateInput{
		OwnerAccountID: p.AccountID,
		OwnerUID:       p.UID,
		Kind:           kind,
		Title:          title,
		Description:    desc,
		Cover:          cover,
		Visibility:     vis,
		Seasons:        seasons,
		Now:            clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "collections.service_unavailable")
		return
	}
	hydrated := h.hydrateCollections(r.Context(), []api.Collection{saved}, nil)
	h.Responder.Created(w, r, hydrated[0])
}

func (h Handlers) getCollection(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	colID := strings.TrimSpace(r.PathValue("collectionId"))
	if colID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "collections.invalid_id")
		return
	}
	c, err := h.Store.GetByID(r.Context(), colID)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "collections.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "collections.service_unavailable")
		return
	}
	if c.Visibility == api.VisibilityPrivate && (viewer == nil || viewer.AccountID != c.OwnerAccountID) {
		h.writeErr(w, r, http.StatusForbidden, "collections.forbidden")
		return
	}
	if c.Visibility == api.VisibilityPrivate {
		w.Header().Set("Cache-Control", "no-store")
	}
	subMap := map[string]bool{}
	if viewer != nil {
		if sub, sErr := h.Store.IsSubscribed(r.Context(), c.CollectionID, viewer.AccountID); sErr == nil && sub {
			subMap[c.CollectionID] = true
		}
	}
	hydrated := h.hydrateCollections(r.Context(), []api.Collection{c}, subMap)
	h.Responder.OK(w, r, hydrated[0])
}

func (h Handlers) updateCollection(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	colID := strings.TrimSpace(r.PathValue("collectionId"))
	if colID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "collections.invalid_id")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "collections.rate_limited", nil)
		return
	}
	defer release()

	var in UpdateCollectionRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	patch := api.UpdateInput{
		CollectionID:   colID,
		ActorAccountID: p.AccountID,
		Now:            clock.Now(h.Clock).UnixMilli(),
	}
	if in.Kind.Set {
		if in.Kind.Null {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "collections.invalid_input")
			return
		}
		k, ok := normalizeKind(in.Kind.Value)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "collections.invalid_input")
			return
		}
		patch.Kind = &k
	}
	if in.Title.Set {
		if in.Title.Null {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "collections.invalid_input")
			return
		}
		t := strings.TrimSpace(in.Title.Value)
		if t == "" || utf8.RuneCountInString(t) > maxTitleRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "collections.invalid_input")
			return
		}
		patch.Title = &t
	}
	if in.Description.Set {
		v := ""
		if !in.Description.Null {
			v = strings.TrimSpace(in.Description.Value)
			if utf8.RuneCountInString(v) > maxDescRunes {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "collections.invalid_input")
				return
			}
		}
		patch.Description = &v
	}
	if in.Cover.Set {
		v := ""
		if !in.Cover.Null {
			v = strings.TrimSpace(in.Cover.Value)
			if utf8.RuneCountInString(v) > maxCoverRunes {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "collections.invalid_input")
				return
			}
		}
		patch.Cover = &v
	}
	if in.Visibility.Set {
		if in.Visibility.Null {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "collections.invalid_input")
			return
		}
		vis, ok := normalizeVisibility(in.Visibility.Value)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "collections.invalid_input")
			return
		}
		patch.Visibility = &vis
	}

	updated, err := h.Store.Update(r.Context(), patch)
	switch {
	case err == nil:
		hydrated := h.hydrateCollections(r.Context(), []api.Collection{updated}, nil)
		h.Responder.OK(w, r, hydrated[0])
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "collections.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "collections.forbidden")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "collections.service_unavailable")
	}
}

func (h Handlers) deleteCollection(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	colID := strings.TrimSpace(r.PathValue("collectionId"))
	if colID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "collections.invalid_id")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "collections.rate_limited", nil)
		return
	}
	defer release()

	err := h.Store.Delete(r.Context(), colID, p.AccountID, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "collections.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "collections.forbidden")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "collections.service_unavailable")
	}
}

func (h Handlers) putSeasons(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	colID := strings.TrimSpace(r.PathValue("collectionId"))
	if colID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "collections.invalid_id")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "collections.rate_limited", nil)
		return
	}
	defer release()

	var in PutSeasonsRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	seasons, errCode := h.validateAndResolveSeasons(r.Context(), p.AccountID, in.Seasons)
	if errCode != "" {
		status := http.StatusUnprocessableEntity
		if errCode == "collections.video_not_found" {
			status = http.StatusNotFound
		} else if errCode == "collections.service_unavailable" {
			status = http.StatusServiceUnavailable
		}
		h.writeErr(w, r, status, errCode)
		return
	}
	updated, err := h.Store.ReplaceSeasons(r.Context(), colID, p.AccountID, seasons, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		hydrated := h.hydrateCollections(r.Context(), []api.Collection{updated}, nil)
		h.Responder.OK(w, r, hydrated[0])
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "collections.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "collections.forbidden")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "collections.service_unavailable")
	}
}

func (h Handlers) subscribe(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	colID := strings.TrimSpace(r.PathValue("collectionId"))
	if colID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "collections.invalid_id")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "collections.rate_limited", nil)
		return
	}
	defer release()

	res, err := h.Store.Subscribe(r.Context(), colID, p.AccountID, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.OK(w, r, SubscriptionData{
			CollectionID:    res.CollectionID,
			Subscribed:      res.Subscribed,
			SubscriberCount: res.SubscriberCount,
		})
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "collections.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "collections.forbidden")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "collections.service_unavailable")
	}
}

func (h Handlers) unsubscribe(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	colID := strings.TrimSpace(r.PathValue("collectionId"))
	if colID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "collections.invalid_id")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "collections.rate_limited", nil)
		return
	}
	defer release()

	res, err := h.Store.Unsubscribe(r.Context(), colID, p.AccountID)
	switch {
	case err == nil:
		h.Responder.OK(w, r, SubscriptionData{
			CollectionID:    res.CollectionID,
			Subscribed:      res.Subscribed,
			SubscriberCount: res.SubscriberCount,
		})
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "collections.not_found")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "collections.service_unavailable")
	}
}

func (h Handlers) listMySubscriptions(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "collections.invalid_pagination", errs...)
		return
	}
	entries, total, err := h.Store.ListSubscriptions(r.Context(), p.AccountID, pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "collections.service_unavailable")
		return
	}
	cols := make([]api.Collection, 0, len(entries))
	subMap := make(map[string]bool, len(entries))
	for _, e := range entries {
		cols = append(cols, e.Collection)
		subMap[e.Collection.CollectionID] = true
	}
	hydrated := h.hydrateCollections(r.Context(), cols, subMap)
	out := make([]SubscriptionItemData, 0, len(entries))
	for i, e := range entries {
		out = append(out, SubscriptionItemData{
			Collection:   hydrated[i],
			SubscribedAt: formatMillis(e.SubscribedAt),
		})
	}
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) listUserCollections(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "collections.invalid_input")
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "collections.invalid_pagination", errs...)
		return
	}
	includePrivate := viewer != nil && viewer.UID == uid
	if includePrivate {
		w.Header().Set("Cache-Control", "no-store")
	}
	rows, total, err := h.Store.ListByOwnerUID(r.Context(), uid, includePrivate, pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "collections.service_unavailable")
		return
	}
	hydrated := h.hydrateCollections(r.Context(), rows, nil)
	h.Responder.OK(w, r, hydrated, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}
