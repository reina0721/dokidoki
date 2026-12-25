// Package httpapi implements the HTTP transport handlers and wire DTOs owned by domains.storefront.
package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/internal/locales"
)

const (
	permVIPWrite  = "admin.commerce.vip.write"
	permMallWrite = "admin.commerce.mall.write"
)

var (
	auditVIPPlanCreate    = audit.Define("storefront.vip_plan.create")
	auditVIPPlanUpdate    = audit.Define("storefront.vip_plan.update")
	auditVIPPlanDelete    = audit.Define("storefront.vip_plan.delete")
	auditVIPAdminGrant    = audit.Define("storefront.vip.admin_adjust")
	auditMallSKUCreate    = audit.Define("storefront.mall_sku.create")
	auditMallSKUUpdate    = audit.Define("storefront.mall_sku.update")
	auditMallSKUDelete    = audit.Define("storefront.mall_sku.delete")
	auditPaidTakedown     = audit.Define("storefront.paid_offering.takedown")
	auditShowcaseTakedown = audit.Define("storefront.showcase_product.takedown")
	auditVIPSubscribe     = audit.Define("storefront.vip.subscribe")
	auditVIPCancel        = audit.Define("storefront.vip.cancel")
	auditPaidPurchase     = audit.Define("storefront.paid_offering.purchase")
	auditMallPurchase     = audit.Define("storefront.mall_sku.purchase")
	auditShowcasePay      = audit.Define("storefront.showcase_order.pay")
	auditShowcaseFulfill  = audit.Define("storefront.showcase_order.fulfill")
)

// Guard structurally matches sessionguard.decisions@1.0.0.
type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireBearerOnly(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

// Handlers binds all 41 HTTP routes owned by domains.storefront.
type Handlers struct {
	Store         api.Store
	Accounts      api.AccountDirectory
	Profiles      api.ProfileCards
	PurposeUpload api.PurposeUploadSigner
	RuntimeCfg    runtimecfg.Reader
	Guard         Guard
	Responder     transport.Responder
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
}

// Register contributes all domains.storefront HTTP routes to transport.http.routes@1.
func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		// Group 1: Platform VIP / Big Member Subscriptions & Coupons
		{Method: http.MethodGet, Path: "/api/v1/vip/plans", Handle: h.Guard.Optional(h.listVIPPlans)},
		{Method: http.MethodGet, Path: "/api/v1/admin/vip/plans", Permission: permVIPWrite, Handle: h.Guard.RequirePermission(permVIPWrite, h.adminListVIPPlans)},
		{Method: http.MethodPost, Path: "/api/v1/admin/vip/plans", Permission: permVIPWrite, Handle: h.Guard.RequirePermission(permVIPWrite, h.adminCreateVIPPlan)},
		{Method: http.MethodPatch, Path: "/api/v1/admin/vip/plans/{planId}", Permission: permVIPWrite, Handle: h.Guard.RequirePermission(permVIPWrite, h.adminUpdateVIPPlan)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/vip/plans/{planId}", Permission: permVIPWrite, Handle: h.Guard.RequirePermission(permVIPWrite, h.adminDeleteVIPPlan)},
		{Method: http.MethodGet, Path: "/api/v1/admin/vip/subscriptions/{uid}", Permission: permVIPWrite, Handle: h.Guard.RequirePermission(permVIPWrite, h.adminGetUserVIP)},
		{Method: http.MethodPost, Path: "/api/v1/admin/vip/subscriptions/{uid}/grant", Permission: permVIPWrite, Handle: h.Guard.RequireBearerOnly(permVIPWrite, h.adminGrantUserVIP)},
		{Method: http.MethodGet, Path: "/api/v1/me/vip", Handle: h.Guard.RequireSession(h.getMyVIP)},
		{Method: http.MethodPost, Path: "/api/v1/me/vip/subscribe", Handle: h.Guard.RequireActiveSession(h.subscribeVIP)},
		{Method: http.MethodPost, Path: "/api/v1/me/vip/cancel", Handle: h.Guard.RequireSession(h.cancelVIP)},
		{Method: http.MethodGet, Path: "/api/v1/me/coupons", Handle: h.Guard.RequireSession(h.listMyCoupons)},

		// Group 2: Paid Columns, Video Courses & Single Pay-Per-View (PPV)
		{Method: http.MethodPost, Path: "/api/v1/creator/paid-offerings", Handle: h.Guard.RequireActiveSession(h.createPaidOffering)},
		{Method: http.MethodGet, Path: "/api/v1/creator/paid-offerings", Handle: h.Guard.RequireSession(h.listCreatorPaidOfferings)},
		{Method: http.MethodPatch, Path: "/api/v1/creator/paid-offerings/{offeringId}", Handle: h.Guard.RequireActiveSession(h.updatePaidOffering)},
		{Method: http.MethodDelete, Path: "/api/v1/creator/paid-offerings/{offeringId}", Handle: h.Guard.RequireActiveSession(h.deletePaidOffering)},
		{Method: http.MethodGet, Path: "/api/v1/paid-offerings", Handle: h.Guard.Optional(h.listPublicPaidOfferings)},
		{Method: http.MethodGet, Path: "/api/v1/paid-offerings/{offeringId}", Handle: h.Guard.Optional(h.getPaidOffering)},
		{Method: http.MethodPost, Path: "/api/v1/paid-offerings/{offeringId}/purchase", Handle: h.Guard.RequireActiveSession(h.purchasePaidOffering)},
		{Method: http.MethodGet, Path: "/api/v1/me/paid-offerings", Handle: h.Guard.RequireSession(h.listMyPaidOfferings)},
		{Method: http.MethodPut, Path: "/api/v1/me/courses/{offeringId}/progress", Handle: h.Guard.RequireActiveSession(h.updateCourseProgress)},
		{Method: http.MethodGet, Path: "/api/v1/me/courses/{offeringId}/progress", Handle: h.Guard.RequireSession(h.getCourseProgress)},
		{Method: http.MethodGet, Path: "/api/v1/admin/paid-offerings", Permission: permMallWrite, Handle: h.Guard.RequirePermission(permMallWrite, h.adminListPaidOfferings)},
		{Method: http.MethodPost, Path: "/api/v1/admin/paid-offerings/{offeringId}/takedown", Permission: permMallWrite, Handle: h.Guard.RequirePermission(permMallWrite, h.adminTakedownPaidOffering)},

		// Group 3: Digital Decoration Mall (Bundles, Limited Stock, Co-Brand Split)
		{Method: http.MethodGet, Path: "/api/v1/mall/decorations", Handle: h.Guard.Optional(h.listMallSKUs)},
		{Method: http.MethodGet, Path: "/api/v1/mall/decorations/{skuId}", Handle: h.Guard.Optional(h.getMallSKU)},
		{Method: http.MethodPost, Path: "/api/v1/mall/decorations/{skuId}/purchase", Handle: h.Guard.RequireActiveSession(h.purchaseMallSKU)},
		{Method: http.MethodGet, Path: "/api/v1/me/mall/orders", Handle: h.Guard.RequireSession(h.listMyMallOrders)},
		{Method: http.MethodGet, Path: "/api/v1/admin/mall/decorations", Permission: permMallWrite, Handle: h.Guard.RequirePermission(permMallWrite, h.adminListMallSKUs)},
		{Method: http.MethodPost, Path: "/api/v1/admin/mall/decorations", Permission: permMallWrite, Handle: h.Guard.RequirePermission(permMallWrite, h.adminCreateMallSKU)},
		{Method: http.MethodPatch, Path: "/api/v1/admin/mall/decorations/{skuId}", Permission: permMallWrite, Handle: h.Guard.RequirePermission(permMallWrite, h.adminUpdateMallSKU)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/mall/decorations/{skuId}", Permission: permMallWrite, Handle: h.Guard.RequirePermission(permMallWrite, h.adminDeleteMallSKU)},

		// Group 4: Creator Merch & Digital Goods Showcase (Stock Reservation & Fulfillment)
		{Method: http.MethodPost, Path: "/api/v1/creator/showcase/products", Handle: h.Guard.RequireActiveSession(h.createShowcaseProduct)},
		{Method: http.MethodGet, Path: "/api/v1/creator/showcase/products", Handle: h.Guard.RequireSession(h.listCreatorShowcaseProducts)},
		{Method: http.MethodPatch, Path: "/api/v1/creator/showcase/products/{productId}", Handle: h.Guard.RequireActiveSession(h.updateShowcaseProduct)},
		{Method: http.MethodDelete, Path: "/api/v1/creator/showcase/products/{productId}", Handle: h.Guard.RequireActiveSession(h.deleteShowcaseProduct)},
		{Method: http.MethodGet, Path: "/api/v1/creators/{uid}/showcase", Handle: h.Guard.Optional(h.listCreatorPublicShowcase)},
		{Method: http.MethodPost, Path: "/api/v1/showcase/products/upload-sessions", Handle: h.Guard.RequireActiveSession(h.createShowcaseUploadSession)},
		{Method: http.MethodPost, Path: "/api/v1/showcase/orders", Handle: h.Guard.RequireActiveSession(h.createShowcaseOrder)},
		{Method: http.MethodGet, Path: "/api/v1/me/showcase/orders", Handle: h.Guard.RequireSession(h.listMyShowcaseOrders)},
		{Method: http.MethodPost, Path: "/api/v1/me/showcase/orders/{orderId}/pay", Handle: h.Guard.RequireActiveSession(h.payShowcaseOrder)},
		{Method: http.MethodPost, Path: "/api/v1/me/showcase/orders/{orderId}/cancel", Handle: h.Guard.RequireSession(h.cancelShowcaseOrder)},
		{Method: http.MethodPost, Path: "/api/v1/me/showcase/orders/{orderId}/confirm-receipt", Handle: h.Guard.RequireActiveSession(h.confirmShowcaseOrderReceipt)},
		{Method: http.MethodPost, Path: "/api/v1/me/showcase/orders/{orderId}/digital-download", Handle: h.Guard.RequireSession(h.presignShowcaseDigitalDownload)},
		{Method: http.MethodGet, Path: "/api/v1/creator/showcase/orders", Handle: h.Guard.RequireSession(h.listCreatorShowcaseOrders)},
		{Method: http.MethodPatch, Path: "/api/v1/creator/showcase/orders/{orderId}/fulfillment", Handle: h.Guard.RequireActiveSession(h.updateShowcaseFulfillment)},
		{Method: http.MethodGet, Path: "/api/v1/admin/showcase/products", Permission: permMallWrite, Handle: h.Guard.RequirePermission(permMallWrite, h.adminListShowcaseProducts)},
		{Method: http.MethodPost, Path: "/api/v1/admin/showcase/products/{productId}/takedown", Permission: permMallWrite, Handle: h.Guard.RequirePermission(permMallWrite, h.adminTakedownShowcaseProduct)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "storefront"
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
	transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "storefront.rate_limited", nil)
}

func (h Handlers) writeStoreErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, api.ErrDisabled):
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.disabled")
	case errors.Is(err, api.ErrInvalidInput):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "storefront.invalid_input")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "storefront.forbidden")
	case errors.Is(err, api.ErrAssetOwnershipMismatch):
		h.writeErr(w, r, http.StatusForbidden, "storefront.asset_ownership_mismatch")
	case errors.Is(err, api.ErrInsufficientFunds):
		h.writeErr(w, r, http.StatusConflict, "storefront.insufficient_funds")
	case errors.Is(err, api.ErrSettlementFailed):
		h.writeErr(w, r, http.StatusBadGateway, "storefront.settlement_failed")
	case errors.Is(err, api.ErrPlanNotFound):
		h.writeErr(w, r, http.StatusNotFound, "storefront.plan_not_found")
	case errors.Is(err, api.ErrPlanInactive):
		h.writeErr(w, r, http.StatusConflict, "storefront.plan_inactive")
	case errors.Is(err, api.ErrSubscriptionNotFound):
		h.writeErr(w, r, http.StatusNotFound, "storefront.subscription_not_found")
	case errors.Is(err, api.ErrCouponNotFound):
		h.writeErr(w, r, http.StatusNotFound, "storefront.coupon_not_found")
	case errors.Is(err, api.ErrCouponUnavailable):
		h.writeErr(w, r, http.StatusConflict, "storefront.coupon_unavailable")
	case errors.Is(err, api.ErrOfferingNotFound):
		h.writeErr(w, r, http.StatusNotFound, "storefront.offering_not_found")
	case errors.Is(err, api.ErrOfferingNotPublished):
		h.writeErr(w, r, http.StatusConflict, "storefront.offering_not_published")
	case errors.Is(err, api.ErrAlreadyPurchased):
		h.writeErr(w, r, http.StatusConflict, "storefront.already_purchased")
	case errors.Is(err, api.ErrCannotBuyOwnOffering):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "storefront.cannot_buy_own_offering")
	case errors.Is(err, api.ErrChapterNotFound):
		h.writeErr(w, r, http.StatusNotFound, "storefront.chapter_not_found")
	case errors.Is(err, api.ErrOfferingNotOwned):
		h.writeErr(w, r, http.StatusForbidden, "storefront.offering_not_owned")
	case errors.Is(err, api.ErrSKUNotFound):
		h.writeErr(w, r, http.StatusNotFound, "storefront.sku_not_found")
	case errors.Is(err, api.ErrSKUInactive):
		h.writeErr(w, r, http.StatusConflict, "storefront.sku_inactive")
	case errors.Is(err, api.ErrOutOfStock):
		h.writeErr(w, r, http.StatusConflict, "storefront.out_of_stock")
	case errors.Is(err, api.ErrInvalidDecorationItems):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "storefront.invalid_decoration_items")
	case errors.Is(err, api.ErrProductNotFound):
		h.writeErr(w, r, http.StatusNotFound, "storefront.product_not_found")
	case errors.Is(err, api.ErrProductInactive):
		h.writeErr(w, r, http.StatusConflict, "storefront.product_inactive")
	case errors.Is(err, api.ErrProductLimitReached):
		h.writeErr(w, r, http.StatusConflict, "storefront.product_limit_reached")
	case errors.Is(err, api.ErrProductHasActiveOrders):
		h.writeErr(w, r, http.StatusConflict, "storefront.product_has_active_orders")
	case errors.Is(err, api.ErrCannotBuyOwnProduct):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "storefront.cannot_buy_own_product")
	case errors.Is(err, api.ErrOrderNotFound):
		h.writeErr(w, r, http.StatusNotFound, "storefront.order_not_found")
	case errors.Is(err, api.ErrOrderExpired):
		h.writeErr(w, r, http.StatusConflict, "storefront.order_expired")
	case errors.Is(err, api.ErrInvalidOrderTransition):
		h.writeErr(w, r, http.StatusConflict, "storefront.invalid_order_transition")
	case errors.Is(err, api.ErrDigitalDownloadUnavail):
		h.writeErr(w, r, http.StatusConflict, "storefront.digital_download_unavailable")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
	}
}

func (h Handlers) parsePage(w http.ResponseWriter, r *http.Request) (transport.OffsetPage, bool) {
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"createdAt"}, "createdAt", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "storefront.invalid_pagination", errs...)
		return transport.OffsetPage{}, false
	}
	return pg, true
}

func (h Handlers) parseUID(w http.ResponseWriter, r *http.Request, param string) (int64, bool) {
	uid, err := strconv.ParseInt(r.PathValue(param), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "storefront.invalid_uid")
		return 0, false
	}
	return uid, true
}

func (h Handlers) resolveAccountByUID(w http.ResponseWriter, r *http.Request, uid int64) (api.AccountSummary, bool) {
	if h.Accounts == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return api.AccountSummary{}, false
	}
	acct, found, err := h.Accounts.ByUID(r.Context(), uid)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return api.AccountSummary{}, false
	}
	if !found || acct.AccountID == "" {
		h.writeErr(w, r, http.StatusNotFound, "storefront.user_not_found")
		return api.AccountSummary{}, false
	}
	return acct, true
}

func pageMeta(pg transport.OffsetPage, total int64) *transport.Meta {
	return &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pg.Page,
			PageSize: pg.PageSize,
			Total:    total,
			HasMore:  int64(pg.Page*pg.PageSize) < total,
		},
	}
}

func (h Handlers) nowMillis() int64 {
	return clock.Now(h.Clock).UnixMilli()
}

func (h Handlers) viewerIsVIP(r *http.Request, principal *access.Principal) bool {
	if h.Store == nil || principal == nil || principal.AccountID == "" {
		return false
	}
	isVIP, err := h.Store.IsAccountEffectiveVIP(r.Context(), principal.AccountID, h.nowMillis())
	return err == nil && isVIP
}
