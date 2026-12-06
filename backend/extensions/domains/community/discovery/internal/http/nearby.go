package httpapi

import (
	"math"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/ranking"
)

func validLatLng(lat, lng float64) bool {
	if math.IsNaN(lat) || math.IsInf(lat, 0) || math.IsNaN(lng) || math.IsInf(lng, 0) {
		return false
	}
	return lat >= -90 && lat <= 90 && lng >= -180 && lng <= 180
}

func (h Handlers) createNearbyCheckIn(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitInteraction(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()

	var in NearbyCheckInRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if in.Lat == nil || in.Lng == nil || !validLatLng(*in.Lat, *in.Lng) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_coordinates")
		return
	}
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	if kind == "" {
		kind = api.KindMoment
	}
	targetID := strings.TrimSpace(in.TargetID)
	title := strings.TrimSpace(in.Title)
	summary := strings.TrimSpace(in.Summary)
	cityCode := strings.TrimSpace(in.CityCode)
	placeName := strings.TrimSpace(in.PlaceName)
	if !isValidKind(kind) || targetID == "" || title == "" ||
		utf8.RuneCountInString(title) > maxTitleRunes ||
		utf8.RuneCountInString(summary) > maxDescRunes ||
		len(cityCode) > maxCityCodeLen ||
		utf8.RuneCountInString(placeName) > maxPlaceNameRunes ||
		!isValidAgeRating(in.AgeRating) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
		return
	}
	ageRating := strings.ToLower(strings.TrimSpace(in.AgeRating))
	if ageRating == "" {
		ageRating = access.RatingAll
	}
	youthApproved := true
	if in.YouthApproved != nil {
		youthApproved = *in.YouthApproved
	}

	h4, h5, h6, h9 := ranking.EncodeGeoHashes(*in.Lat, *in.Lng)
	saved, err := h.Store.CreateGeoItem(r.Context(), api.GeoItem{
		Kind:            kind,
		TargetID:        targetID,
		Title:           title,
		Summary:         summary,
		CoverURL:        strings.TrimSpace(in.CoverURL),
		AuthorAccountID: p.AccountID,
		AuthorUID:       p.UID,
		CityCode:        cityCode,
		PlaceName:       placeName,
		Lat:             *in.Lat,
		Lng:             *in.Lng,
		GeoHash4:        h4,
		GeoHash5:        h5,
		GeoHash6:        h6,
		GeoHash9:        h9,
		Tags:            normalizeStringList(in.Tags, maxTagsCount, maxTagRunes),
		Topics:          normalizeStringList(in.Topics, maxTagsCount, maxTagRunes),
		AgeRating:       ageRating,
		YouthApproved:   youthApproved,
		CreatedAt:       h.nowMillis(),
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
		return
	}
	cards := h.fetchProfileMap(r.Context(), []string{saved.AuthorAccountID})
	card, hasCard := cards[saved.AuthorAccountID]
	h.Responder.Created(w, r, toGeoItemDTO(saved, nil, toAuthorCard(card, hasCard)))
}

func (h Handlers) queryNearby(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	youthOnly, ok := h.checkListCompliance(w, r, viewer)
	if !ok {
		return
	}
	q := r.URL.Query()
	rawLat := strings.TrimSpace(q.Get("lat"))
	rawLng := strings.TrimSpace(q.Get("lng"))
	cityCode := strings.TrimSpace(q.Get("cityCode"))

	hasLat := rawLat != ""
	hasLng := rawLng != ""
	var lat, lng float64
	hasCoords := false
	if hasLat || hasLng {
		if !hasLat || !hasLng {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_coordinates")
			return
		}
		var err1, err2 error
		lat, err1 = strconv.ParseFloat(rawLat, 64)
		lng, err2 = strconv.ParseFloat(rawLng, 64)
		if err1 != nil || err2 != nil || !validLatLng(lat, lng) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_coordinates")
			return
		}
		hasCoords = true
	} else if cityCode == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_coordinates")
		return
	}

	ctx := r.Context()
	cfg := h.settings(ctx)
	precision := cfg.DefaultGeoPrecision
	if rawPrec := strings.TrimSpace(q.Get("precision")); rawPrec != "" {
		p, err := strconv.Atoi(rawPrec)
		if err != nil || p < config.MinGeoPrecision || p > config.MaxGeoPrecision {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_coordinates")
			return
		}
		precision = p
	}

	kind := strings.ToLower(strings.TrimSpace(q.Get("kind")))
	if kind != "" && !isValidKind(kind) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_input")
		return
	}

	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "discovery.invalid_pagination", errs...)
		return
	}

	filter, err := h.buildContentFilter(ctx, viewer, youthOnly)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
		return
	}

	var cells []string
	if hasCoords {
		_, cells = ranking.GeoHashQueryCells(lat, lng, uint(precision))
	}
	rawItems, err := h.Store.QueryNearbyGeoItems(ctx, api.NearbyQuery{
		Precision: precision,
		Cells:     cells,
		CityCode:  cityCode,
		Kind:      kind,
		YouthOnly: youthOnly,
		Limit:     400,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "discovery.service_unavailable")
		return
	}

	ranked := ranking.RankNearby(rawItems, hasCoords, lat, lng, filter, h.nowMillis())
	total := int64(len(ranked))
	start := int(pg.Skip())
	if start >= len(ranked) {
		h.Responder.OK(w, r, []GeoItemDTO{}, &transport.Meta{
			Page: &transport.PageMeta{Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: false},
		})
		return
	}
	end := min(start+pg.PageSize, len(ranked))
	pageSlice := ranked[start:end]

	authorIDs := make([]string, 0, len(pageSlice))
	for _, rItem := range pageSlice {
		authorIDs = append(authorIDs, rItem.Item.AuthorAccountID)
	}
	cards := h.fetchProfileMap(ctx, authorIDs)

	items := make([]GeoItemDTO, 0, len(pageSlice))
	for _, rItem := range pageSlice {
		card, hasCard := cards[rItem.Item.AuthorAccountID]
		var distPtr *float64
		if rItem.HasDistance {
			rounded := math.Round(rItem.DistanceKM*1000.0) / 1000.0
			distPtr = &rounded
		}
		items = append(items, toGeoItemDTO(rItem.Item, distPtr, toAuthorCard(card, hasCard)))
	}
	h.Responder.OK(w, r, items, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pg.Page,
			PageSize: pg.PageSize,
			Total:    total,
			HasMore:  int64(end) < total,
		},
	})
}
