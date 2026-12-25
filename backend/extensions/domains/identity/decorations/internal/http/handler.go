package httpapi

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/decorations/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/decorations/internal/locales"
)

var (
	auditCatalogUpsert = audit.Define("decorations.catalog.upsert")
	auditCatalogDelete = audit.Define("decorations.catalog.delete")
	auditGrantItem     = audit.Define("decorations.grant")
	auditRevokeItem    = audit.Define("decorations.revoke")

	itemIDPattern   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	colorHexPattern = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)
)

const (
	permDecorationsWrite = "admin.decorations.write"
	permUsersRead        = "admin.users.read"

	maxNameRunes        = 100
	maxDescriptionRunes = 500
	maxAssetKeyLength   = 512
)

type adminCatalogLister interface {
	ListAdminCatalog(ctx context.Context, slot, activeFilter string) ([]api.CatalogItem, error)
}

// AccountSummary structurally matches accounts.directory@1.
type AccountSummary = domain.AccountSummary

// AccountDirectory structurally matches accounts.directory@1.
type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]AccountSummary, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]AccountSummary, error)
}

// Guard structurally matches sessionguard.decisions@1.
type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

// Handlers binds the HTTP transport routes owned by domains.decorations.
type Handlers struct {
	Store     api.Store
	Accounts  AccountDirectory
	Guard     Guard
	Responder transport.Responder
	Audit     audit.Recorder
	Admission admission.Policy
	Clock     clock.Source
}

// Register contributes all digital decorations routes to the HTTP router.
func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodGet, Path: "/api/v1/decorations/catalog", Handle: h.Guard.Optional(h.listCatalog)},
		{Method: http.MethodGet, Path: "/api/v1/me/decorations", Handle: h.Guard.RequireSession(h.getMyDecorations)},
		{Method: http.MethodPut, Path: "/api/v1/me/decorations/equipped", Handle: h.Guard.RequireActiveSession(h.updateEquipped)},
		{Method: http.MethodGet, Path: "/api/v1/admin/decorations/catalog", Permission: permDecorationsWrite, Handle: h.Guard.RequirePermission(permDecorationsWrite, h.adminListCatalog)},
		{Method: http.MethodPost, Path: "/api/v1/admin/decorations/catalog", Permission: permDecorationsWrite, Handle: h.Guard.RequirePermission(permDecorationsWrite, h.adminUpsertCatalog)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/decorations/catalog/{itemId}", Permission: permDecorationsWrite, Handle: h.Guard.RequirePermission(permDecorationsWrite, h.adminDeleteCatalog)},
		{Method: http.MethodGet, Path: "/api/v1/admin/users/{uid}/decorations", Permission: permUsersRead, Handle: h.Guard.RequirePermission(permUsersRead, h.adminGetUserDecorations)},
		{Method: http.MethodPost, Path: "/api/v1/admin/users/{uid}/decorations", Permission: permDecorationsWrite, Handle: h.Guard.RequirePermission(permDecorationsWrite, h.adminGrant)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/users/{uid}/decorations/{itemId}", Permission: permDecorationsWrite, Handle: h.Guard.RequirePermission(permDecorationsWrite, h.adminRevoke)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "decorations"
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

func (h Handlers) writeRateLimited(w http.ResponseWriter, r *http.Request, retryAfter int) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "decorations.rate_limited", nil)
}

func (h Handlers) listCatalog(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	slot := strings.TrimSpace(r.URL.Query().Get("slot"))
	if slot != "" && !api.ValidSlot(slot) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "decorations.invalid_slot")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "decorations.service_unavailable")
		return
	}
	items, err := h.Store.ListCatalog(r.Context(), slot)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "decorations.service_unavailable")
		return
	}
	out := make([]CatalogItemData, 0, len(items))
	for _, item := range items {
		out = append(out, toCatalogItemData(item))
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) getMyDecorations(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "decorations.service_unavailable")
		return
	}
	items, equipped, err := h.Store.GetMyDecorations(r.Context(), p.AccountID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "decorations.service_unavailable")
		return
	}
	outItems := make([]UserDecorationData, 0, len(items))
	for _, it := range items {
		outItems = append(outItems, toUserDecorationData(it))
	}
	h.Responder.OK(w, r, MyDecorationsData{
		Items:    outItems,
		Equipped: toEquippedData(equipped),
	})
}

func (h Handlers) updateEquipped(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	var req UpdateEquippedRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	for _, rawID := range []string{
		req.AvatarFrameItemID,
		req.SpaceBgItemID,
		req.CommentBubbleItemID,
		req.NicknameColorItemID,
		req.FanBadgeItemID,
	} {
		trimmed := strings.TrimSpace(rawID)
		if trimmed != "" && !itemIDPattern.MatchString(trimmed) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "decorations.invalid_item_id")
			return
		}
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "decorations.service_unavailable")
		return
	}
	saved, err := h.Store.Equip(r.Context(), p.AccountID, api.EquipInput{
		AvatarFrameItemID:   strings.TrimSpace(req.AvatarFrameItemID),
		SpaceBgItemID:       strings.TrimSpace(req.SpaceBgItemID),
		CommentBubbleItemID: strings.TrimSpace(req.CommentBubbleItemID),
		NicknameColorItemID: strings.TrimSpace(req.NicknameColorItemID),
		FanBadgeItemID:      strings.TrimSpace(req.FanBadgeItemID),
	})
	switch {
	case errors.Is(err, api.ErrItemNotFound):
		h.writeErr(w, r, http.StatusNotFound, "decorations.item_not_found")
		return
	case errors.Is(err, api.ErrSlotMismatch):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "decorations.slot_mismatch")
		return
	case errors.Is(err, api.ErrNotOwned):
		h.writeErr(w, r, http.StatusForbidden, "decorations.not_owned")
		return
	case errors.Is(err, api.ErrItemExpired):
		h.writeErr(w, r, http.StatusForbidden, "decorations.item_expired")
		return
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "decorations.service_unavailable")
		return
	}
	h.Responder.OK(w, r, toEquippedData(saved))
}

func (h Handlers) adminListCatalog(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	slot := strings.TrimSpace(q.Get("slot"))
	if slot != "" && !api.ValidSlot(slot) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "decorations.invalid_slot")
		return
	}
	active := strings.TrimSpace(q.Get("active"))
	switch active {
	case "", "all", "true", "false":
	default:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "decorations.invalid_active")
		return
	}
	lister, ok := h.Store.(adminCatalogLister)
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "decorations.service_unavailable")
		return
	}
	items, err := lister.ListAdminCatalog(r.Context(), slot, active)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "decorations.service_unavailable")
		return
	}
	out := make([]CatalogItemData, 0, len(items))
	for _, item := range items {
		out = append(out, toCatalogItemData(item))
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) adminGetUserDecorations(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "decorations.invalid_uid")
		return
	}
	if h.Accounts == nil || h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "decorations.service_unavailable")
		return
	}
	acc, found, err := h.Accounts.ByUID(r.Context(), uid)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "decorations.service_unavailable")
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "decorations.user_not_found")
		return
	}
	items, equipped, err := h.Store.GetMyDecorations(r.Context(), acc.AccountID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "decorations.service_unavailable")
		return
	}
	outItems := make([]UserDecorationData, 0, len(items))
	for _, it := range items {
		outItems = append(outItems, toUserDecorationData(it))
	}
	h.Responder.OK(w, r, MyDecorationsData{
		Items:    outItems,
		Equipped: toEquippedData(equipped),
	})
}

func (h Handlers) adminUpsertCatalog(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var req UpsertCatalogRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	itemID := strings.TrimSpace(req.ItemID)
	if itemID != "" && !itemIDPattern.MatchString(itemID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "decorations.invalid_item_id")
		return
	}
	slot := strings.TrimSpace(req.Slot)
	if !api.ValidSlot(slot) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "decorations.invalid_slot")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || utf8.RuneCountInString(name) > maxNameRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "decorations.invalid_name")
		return
	}
	desc := strings.TrimSpace(req.Description)
	if utf8.RuneCountInString(desc) > maxDescriptionRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "decorations.invalid_description")
		return
	}
	assetKey := strings.TrimSpace(req.AssetKey)
	if len(assetKey) > maxAssetKeyLength {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "decorations.invalid_asset_key")
		return
	}
	colorHex := strings.TrimSpace(req.ColorHex)
	if colorHex != "" && !colorHexPattern.MatchString(colorHex) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "decorations.invalid_color_hex")
		return
	}
	active := true
	if req.Active != nil {
		active = *req.Active
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "decorations.service_unavailable")
		return
	}
	saved, err := h.Store.UpsertCatalog(r.Context(), api.UpsertCatalogInput{
		ItemID:      itemID,
		Slot:        slot,
		Name:        name,
		Description: desc,
		AssetKey:    assetKey,
		ColorHex:    colorHex,
		FreeForAll:  req.FreeForAll,
		Active:      active,
	})
	refID := saved.ItemID
	if refID == "" {
		refID = itemID
	}
	event := audit.Event{
		Action:  auditCatalogUpsert,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("decoration_item", refID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit emitter isolates recording failures from HTTP responses.
		h.writeErr(w, r, http.StatusServiceUnavailable, "decorations.service_unavailable")
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit emitter isolates recording failures from HTTP responses.
	h.Responder.OK(w, r, toCatalogItemData(saved))
}

func (h Handlers) adminDeleteCatalog(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	itemID := strings.TrimSpace(r.PathValue("itemId"))
	if !itemIDPattern.MatchString(itemID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "decorations.invalid_item_id")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "decorations.service_unavailable")
		return
	}
	deleted, err := h.Store.DeleteCatalog(r.Context(), itemID)
	event := audit.Event{
		Action:  auditCatalogDelete,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("decoration_item", itemID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit emitter isolates recording failures from HTTP responses.
		h.writeErr(w, r, http.StatusServiceUnavailable, "decorations.service_unavailable")
		return
	}
	if !deleted {
		event.Outcome = audit.Unchanged
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit emitter isolates recording failures from HTTP responses.
		h.writeErr(w, r, http.StatusNotFound, "decorations.item_not_found")
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit emitter isolates recording failures from HTTP responses.
	h.Responder.NoContent(w, r)
}

func (h Handlers) adminGrant(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "decorations.invalid_uid")
		return
	}
	var req GrantDecorationRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	itemID := strings.TrimSpace(req.ItemID)
	if !itemIDPattern.MatchString(itemID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "decorations.invalid_item_id")
		return
	}
	nowMillis := clock.Now(h.Clock).UnixMilli()
	if req.ExpiresAt.Value > 0 && req.ExpiresAt.Value <= nowMillis {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "decorations.invalid_expires_at")
		return
	}
	if h.Accounts == nil || h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "decorations.service_unavailable")
		return
	}
	acc, found, err := h.Accounts.ByUID(r.Context(), uid)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "decorations.service_unavailable")
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "decorations.user_not_found")
		return
	}
	granted, err := h.Store.Grant(r.Context(), api.GrantDecorationInput{
		AccountID: acc.AccountID,
		ItemID:    itemID,
		ExpiresAt: req.ExpiresAt.Value,
		Source:    strings.TrimSpace(req.Source),
	})
	event := audit.Event{
		Action:  auditGrantItem,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("account", acc.AccountID),
		Outcome: audit.Succeeded,
	}
	if errors.Is(err, api.ErrItemNotFound) {
		event.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit emitter isolates recording failures from HTTP responses.
		h.writeErr(w, r, http.StatusNotFound, "decorations.item_not_found")
		return
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit emitter isolates recording failures from HTTP responses.
		h.writeErr(w, r, http.StatusServiceUnavailable, "decorations.service_unavailable")
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit emitter isolates recording failures from HTTP responses.
	h.Responder.OK(w, r, toUserDecorationData(granted))
}

func (h Handlers) adminRevoke(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "decorations.invalid_uid")
		return
	}
	itemID := strings.TrimSpace(r.PathValue("itemId"))
	if !itemIDPattern.MatchString(itemID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "decorations.invalid_item_id")
		return
	}
	if h.Accounts == nil || h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "decorations.service_unavailable")
		return
	}
	acc, found, err := h.Accounts.ByUID(r.Context(), uid)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "decorations.service_unavailable")
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "decorations.user_not_found")
		return
	}
	deleted, err := h.Store.Revoke(r.Context(), acc.AccountID, itemID)
	event := audit.Event{
		Action:  auditRevokeItem,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("account", acc.AccountID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit emitter isolates recording failures from HTTP responses.
		h.writeErr(w, r, http.StatusServiceUnavailable, "decorations.service_unavailable")
		return
	}
	if !deleted {
		event.Outcome = audit.Unchanged
		_ = audit.Emit(r.Context(), h.Audit, event) // Audit emitter isolates recording failures from HTTP responses.
		h.writeErr(w, r, http.StatusNotFound, "decorations.grant_not_found")
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, event) // Audit emitter isolates recording failures from HTTP responses.
	h.Responder.NoContent(w, r)
}
