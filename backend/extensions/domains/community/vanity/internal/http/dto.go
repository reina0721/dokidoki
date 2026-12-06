package httpapi

import (
	"fmt"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/api"
)

type handleProfileDTO struct {
	Handle           string `json:"handle"`
	NormalizedHandle string `json:"normalizedHandle"`
	UID              int64  `json:"uid"`
	CanonicalPath    string `json:"canonicalPath"`
	Username         string `json:"username,omitempty"`
	Nickname         string `json:"nickname,omitempty"`
	Avatar           string `json:"avatar,omitempty"`
	Signature        string `json:"signature,omitempty"`
	UpdatedAt        int64  `json:"updatedAt"`
}

type myHandleDTO struct {
	HasHandle        bool   `json:"hasHandle"`
	Handle           string `json:"handle,omitempty"`
	NormalizedHandle string `json:"normalizedHandle,omitempty"`
	UID              int64  `json:"uid,omitempty"`
	ShortPath        string `json:"shortPath,omitempty"`
	CreatedAt        int64  `json:"createdAt,omitempty"`
	UpdatedAt        int64  `json:"updatedAt,omitempty"`
}

type putHandleRequest struct {
	Handle string `json:"handle"`
}

type vaultEntryDTO struct {
	EntryID           string `json:"entryId"`
	Kind              string `json:"kind"`
	Number            int64  `json:"number"`
	Status            string `json:"status"`
	Tier              string `json:"tier"`
	AssignedAccountID string `json:"assignedAccountId,omitempty"`
	Note              string `json:"note,omitempty"`
	CreatedBy         string `json:"createdBy,omitempty"`
	CreatedAt         int64  `json:"createdAt"`
	UpdatedAt         int64  `json:"updatedAt"`
	ClaimedAt         *int64 `json:"claimedAt,omitempty"`
}

type createVaultEntryRequest struct {
	Kind   string `json:"kind"`
	Number int64  `json:"number"`
	Status string `json:"status,omitempty"`
	Tier   string `json:"tier,omitempty"`
	Note   string `json:"note,omitempty"`
}

type skipRuleDTO struct {
	RuleID      string  `json:"ruleId"`
	Kind        string  `json:"kind"`
	PatternType string  `json:"patternType"`
	Start       int64   `json:"start,omitempty"`
	End         int64   `json:"end,omitempty"`
	Suffix      string  `json:"suffix,omitempty"`
	MinDigits   int     `json:"minDigits,omitempty"`
	Numbers     []int64 `json:"numbers,omitempty"`
	Enabled     bool    `json:"enabled"`
	Note        string  `json:"note,omitempty"`
	UpdatedBy   string  `json:"updatedBy,omitempty"`
	UpdatedAt   int64   `json:"updatedAt,omitempty"`
}

type putSkipRulesRequest struct {
	Kind  string        `json:"kind"`
	Rules []skipRuleDTO `json:"rules"`
}

type voucherDTO struct {
	VoucherID      string   `json:"voucherId"`
	VoucherCode    string   `json:"voucherCode"`
	TargetUID      *int64   `json:"targetUid,omitempty"`
	AllowedTiers   []string `json:"allowedTiers,omitempty"`
	OwnerAccountID string   `json:"ownerAccountId,omitempty"`
	Status         string   `json:"status"`
	RedeemedUID    *int64   `json:"redeemedUid,omitempty"`
	PreviousUID    *int64   `json:"previousUid,omitempty"`
	Note           string   `json:"note,omitempty"`
	ExpiresAt      *int64   `json:"expiresAt,omitempty"`
	CreatedAt      int64    `json:"createdAt"`
	RedeemedAt     *int64   `json:"redeemedAt,omitempty"`
}

type issueVoucherRequest struct {
	VoucherCode    string   `json:"voucherCode,omitempty"`
	TargetUID      *int64   `json:"targetUid,omitempty"`
	AllowedTiers   []string `json:"allowedTiers,omitempty"`
	OwnerUID       *int64   `json:"ownerUid,omitempty"`
	OwnerAccountID string   `json:"ownerAccountId,omitempty"`
	Note           string   `json:"note,omitempty"`
	ExpiresInDays  *int     `json:"expiresInDays,omitempty"`
	ExpiresAt      *int64   `json:"expiresAt,omitempty"`
}

type redeemVoucherRequest struct {
	VoucherCode string `json:"voucherCode"`
	TargetUID   *int64 `json:"targetUid,omitempty"`
}

type redeemVoucherReply struct {
	Voucher     voucherDTO `json:"voucher"`
	PreviousUID int64      `json:"previousUid"`
	NewUID      int64      `json:"newUid"`
}

func toVaultEntryDTO(v api.VaultEntry) vaultEntryDTO {
	return vaultEntryDTO{
		EntryID:           v.EntryID,
		Kind:              v.Kind,
		Number:            v.Number,
		Status:            v.Status,
		Tier:              v.Tier,
		AssignedAccountID: v.AssignedAccountID,
		Note:              v.Note,
		CreatedBy:         v.CreatedBy,
		CreatedAt:         v.CreatedAt,
		UpdatedAt:         v.UpdatedAt,
		ClaimedAt:         v.ClaimedAt,
	}
}

func toSkipRuleDTO(r api.SkipRule) skipRuleDTO {
	return skipRuleDTO{
		RuleID:      r.RuleID,
		Kind:        r.Kind,
		PatternType: r.PatternType,
		Start:       r.Start,
		End:         r.End,
		Suffix:      r.Suffix,
		MinDigits:   r.MinDigits,
		Numbers:     r.Numbers,
		Enabled:     r.Enabled,
		Note:        r.Note,
		UpdatedBy:   r.UpdatedBy,
		UpdatedAt:   r.UpdatedAt,
	}
}

func toVoucherDTO(v api.Voucher) voucherDTO {
	return voucherDTO{
		VoucherID:      v.VoucherID,
		VoucherCode:    v.VoucherCode,
		TargetUID:      v.TargetUID,
		AllowedTiers:   v.AllowedTiers,
		OwnerAccountID: v.OwnerAccountID,
		Status:         v.Status,
		RedeemedUID:    v.RedeemedUID,
		PreviousUID:    v.PreviousUID,
		Note:           v.Note,
		ExpiresAt:      v.ExpiresAt,
		CreatedAt:      v.CreatedAt,
		RedeemedAt:     v.RedeemedAt,
	}
}

func canonicalUserPath(uid int64) string {
	return fmt.Sprintf("/users/%d", uid)
}
