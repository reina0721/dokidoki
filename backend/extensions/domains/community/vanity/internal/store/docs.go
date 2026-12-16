package store

import (
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/api"
)

type vaultDoc struct {
	EntryID           string `store:"entryId"`
	Kind              string `store:"kind"`
	Number            int64  `store:"number"`
	Status            string `store:"status"`
	PrevStatus        string `store:"prevStatus,omitempty"`
	Tier              string `store:"tier"`
	AssignedAccountID string `store:"assignedAccountId,omitempty"`
	Note              string `store:"note,omitempty"`
	CreatedBy         string `store:"createdBy,omitempty"`
	CreatedAt         int64  `store:"createdAt"`
	UpdatedAt         int64  `store:"updatedAt"`
	ClaimedAt         *int64 `store:"claimedAt,omitempty"`
	ReservedUntil     *int64 `store:"reservedUntil,omitempty"`
}

func (d vaultDoc) toAPI() api.VaultEntry {
	return api.VaultEntry{
		EntryID:           d.EntryID,
		Kind:              d.Kind,
		Number:            d.Number,
		Status:            d.Status,
		Tier:              d.Tier,
		AssignedAccountID: d.AssignedAccountID,
		Note:              d.Note,
		CreatedBy:         d.CreatedBy,
		CreatedAt:         d.CreatedAt,
		UpdatedAt:         d.UpdatedAt,
		ClaimedAt:         d.ClaimedAt,
		ReservedUntil:     d.ReservedUntil,
	}
}

type skipRuleDoc struct {
	RuleID      string  `store:"ruleId"`
	Kind        string  `store:"kind"`
	PatternType string  `store:"patternType"`
	Start       int64   `store:"start,omitempty"`
	End         int64   `store:"end,omitempty"`
	Suffix      string  `store:"suffix,omitempty"`
	MinDigits   int     `store:"minDigits,omitempty"`
	Numbers     []int64 `store:"numbers,omitempty"`
	Enabled     bool    `store:"enabled"`
	Note        string  `store:"note,omitempty"`
	UpdatedBy   string  `store:"updatedBy,omitempty"`
	UpdatedAt   int64   `store:"updatedAt"`
}

func (d skipRuleDoc) toAPI() api.SkipRule {
	return api.SkipRule{
		RuleID:      d.RuleID,
		Kind:        d.Kind,
		PatternType: d.PatternType,
		Start:       d.Start,
		End:         d.End,
		Suffix:      d.Suffix,
		MinDigits:   d.MinDigits,
		Numbers:     slices.Clone(d.Numbers),
		Enabled:     d.Enabled,
		Note:        d.Note,
		UpdatedBy:   d.UpdatedBy,
		UpdatedAt:   d.UpdatedAt,
	}
}

type voucherDoc struct {
	VoucherID           string   `store:"voucherId"`
	VoucherCode         string   `store:"voucherCode"`
	TargetUID           *int64   `store:"targetUid,omitempty"`
	AllowedTiers        []string `store:"allowedTiers,omitempty"`
	OwnerAccountID      string   `store:"ownerAccountId,omitempty"`
	Status              string   `store:"status"`
	RedeemedByAccountID string   `store:"redeemedByAccountId,omitempty"`
	RedeemedUID         *int64   `store:"redeemedUid,omitempty"`
	PreviousUID         *int64   `store:"previousUid,omitempty"`
	Note                string   `store:"note,omitempty"`
	IssuedBy            string   `store:"issuedBy,omitempty"`
	ExpiresAt           *int64   `store:"expiresAt,omitempty"`
	ReservedUntil       *int64   `store:"reservedUntil,omitempty"`
	CreatedAt           int64    `store:"createdAt"`
	RedeemedAt          *int64   `store:"redeemedAt,omitempty"`
}

func (d voucherDoc) toAPI() api.Voucher {
	return api.Voucher{
		VoucherID:           d.VoucherID,
		VoucherCode:         d.VoucherCode,
		TargetUID:           d.TargetUID,
		AllowedTiers:        slices.Clone(d.AllowedTiers),
		OwnerAccountID:      d.OwnerAccountID,
		Status:              d.Status,
		RedeemedByAccountID: d.RedeemedByAccountID,
		RedeemedUID:         d.RedeemedUID,
		PreviousUID:         d.PreviousUID,
		Note:                d.Note,
		IssuedBy:            d.IssuedBy,
		ExpiresAt:           d.ExpiresAt,
		ReservedUntil:       d.ReservedUntil,
		CreatedAt:           d.CreatedAt,
		RedeemedAt:          d.RedeemedAt,
	}
}

type handleDoc struct {
	AccountID        string `store:"accountId"`
	UID              int64  `store:"uid"`
	Handle           string `store:"handle"`
	NormalizedHandle string `store:"normalizedHandle"`
	CreatedAt        int64  `store:"createdAt"`
	UpdatedAt        int64  `store:"updatedAt"`
}

func (d handleDoc) toAPI() api.HandleRecord {
	return api.HandleRecord{
		AccountID:        d.AccountID,
		UID:              d.UID,
		Handle:           d.Handle,
		NormalizedHandle: d.NormalizedHandle,
		CreatedAt:        d.CreatedAt,
		UpdatedAt:        d.UpdatedAt,
	}
}
